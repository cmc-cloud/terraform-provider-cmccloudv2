package cmccloudv2

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func resourceManagedMysqlInstance() *schema.Resource {
	return &schema.Resource{
		Description: "Manages an instance of the MySQL service (`cmccloudv2_managed_mysql_*`). The older `cmccloudv2_mysql_*` resources belong to a different service and can not be used with this one",
		Create:      resourceManagedMysqlInstanceCreate,
		Read:        resourceManagedMysqlInstanceRead,
		Update:      resourceManagedMysqlInstanceUpdate,
		Delete:      managedMysqlEngine.crud(deleteManagedDatabaseInstance),
		Importer: &schema.ResourceImporter{
			State: resourceManagedMysqlInstanceImport,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(120 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(30 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedMysqlInstanceSchema(),
		CustomizeDiff: customizeManagedMysqlInstanceDiff,
	}
}

// api tăng ổ đĩa online chỉ hỗ trợ tới mức này, lớn hơn phải dùng api resize
const managedMysqlMaxOnlineVolumeSize = 2000

// các trường chỉ đặt được khi tạo, instance restore luôn giống instance nguồn
var managedMysqlCreateOnlyKeys = []string{"billing_mode", "version", "mode", "volume_type", "lb_subnet_id"}

var managedMysqlResizeKeys = []string{"flavor_id", "cluster_size"}

var managedMysqlAutoscalingKeys = []string{
	"enable_storage_autoscaling", "storage_autoscaling_threshold", "storage_autoscaling_increment", "storage_autoscaling_max",
}

var managedMysqlBackupKeys = []string{"enable_backup", "backup_creation_cron", "retention_max_age", "enable_pitr"}

var managedMysqlCidrKeys = []string{"lb_source_cidrs", "lb_dashboard_source_cidrs"}

// getManagedMysqlInstanceValues chuyển dữ liệu của api sang các trường trong schema
func getManagedMysqlInstanceValues(c gocmcapiv2.ManagedMysqlInstance) map[string]interface{} {
	return map[string]interface{}{
		"name":                          c.Name,
		"billing_mode":                  c.BillingMode,
		"version":                       c.Version,
		"mode":                          c.Mode,
		"cluster_size":                  int(c.ClusterSize),
		"flavor_id":                     c.FlavorID,
		"volume_type":                   c.VolumeType,
		"volume_size":                   int(c.VolumeSize),
		"lb_subnet_id":                  c.LbSubnetID,
		"proxy_domain":                  c.ProxyDomain,
		"enable_storage_autoscaling":    bool(c.EnableStorageAutoscaling),
		"storage_autoscaling_threshold": int(c.StorageAutoscalingThreshold),
		"storage_autoscaling_increment": int(c.StorageAutoscalingIncrement),
		"storage_autoscaling_max":       int(c.StorageAutoscalingMax),
		"enable_backup":                 bool(c.EnableBackup),
		"backup_creation_cron":          c.BackupCreationCron,
		"retention_max_age":             int(c.RetentionMaxAge),
		"enable_pitr":                   bool(c.EnablePitr),
		"config_template_id":            c.ConfigTemplateID,
		"proxy_ip":                      c.ProxyIP,
		"status":                        c.Status,
		"created_at":                    c.Created,
	}
}

func getManagedMysqlInstance(meta interface{}, id string) (gocmcapiv2.ManagedMysqlInstance, error) {
	client := getClient(meta)
	if err := client.ManagedMysql.Sync(id); err != nil {
		// vẫn dùng được dữ liệu của lần đồng bộ trước
		gocmcapiv2.Logo("[WARN] can not sync mysql instance "+id+": ", err.Error())
	}
	return client.ManagedMysql.Get(id)
}

// getManagedMysqlConfigFields trả về cấu hình đang chạy, nil nếu instance không hỗ trợ hoặc chưa sẵn sàng
func getManagedMysqlConfigFields(meta interface{}, instance gocmcapiv2.ManagedMysqlInstance) (managedDatabaseFields, error) {
	if !bool(instance.SupportConfiguration) || !strings.EqualFold(instance.Status, "active") {
		return nil, nil
	}
	config, err := getClient(meta).ManagedMysql.GetConfig(instance.ID)
	if err != nil {
		return nil, fmt.Errorf("error reading configuration of instance %s: %w", instance.ID, err)
	}
	return indexManagedDatabaseFields(config.Fields), nil
}

// getManagedMysqlConfigChanges trả về các config cần gửi lên api Configuration và metadata của chúng
func getManagedMysqlConfigChanges(d managedDatabaseGetter, meta interface{}, id string) (map[string]interface{}, managedDatabaseFields, error) {
	desired := d.Get("configs").(map[string]interface{})
	if len(desired) == 0 {
		return nil, nil, nil
	}
	instance, err := getClient(meta).ManagedMysql.Get(id)
	if err != nil {
		return nil, nil, err
	}
	fields, err := getManagedMysqlConfigFields(meta, instance)
	if err != nil {
		return nil, nil, err
	}
	if fields == nil {
		return nil, nil, fmt.Errorf("this instance does not support configuration update")
	}
	changed, err := getChangedManagedDatabaseConfigs(desired, fields)
	return changed, fields, err
}

// ---------------------------------------------------------------------
// Kiểm tra ở bước plan
// ---------------------------------------------------------------------

func customizeManagedMysqlInstanceDiff(diff *schema.ResourceDiff, meta interface{}) error {
	if diff.NewValueKnown("mode") && diff.NewValueKnown("cluster_size") {
		isCluster, hasSize := diff.Get("mode").(string) == "cluster", diff.Get("cluster_size").(int) > 0
		if isCluster && !hasSize {
			return fmt.Errorf("`cluster_size` is required when `mode` is `cluster`")
		}
		if !isCluster && hasSize {
			return fmt.Errorf("`cluster_size` can only be set when `mode` is `cluster`")
		}
	}
	if diff.NewValueKnown("enable_pitr") && diff.NewValueKnown("enable_backup") && diff.Get("enable_pitr").(bool) && !diff.Get("enable_backup").(bool) {
		return fmt.Errorf("`enable_pitr` requires `enable_backup`")
	}
	if diff.Id() == "" {
		return checkManagedMysqlInstanceCreate(diff, meta)
	}
	return checkManagedMysqlInstanceUpdate(diff, meta)
}

func checkManagedMysqlInstanceCreate(diff *schema.ResourceDiff, meta interface{}) error {
	if meta == nil {
		return nil
	}
	restore := getFirstManagedDatabaseRestore(diff)
	if restore == nil {
		// instance restore dùng version của instance nguồn, có thể không còn trong danh sách
		if diff.NewValueKnown("version") {
			if err := checkManagedDatabaseVersion(managedMysqlEngine, meta, diff.Get("version").(string)); err != nil {
				return err
			}
		}
	} else if sourceId := restore["source_instance_id"].(string); sourceId != "" && diff.NewValueKnown("restore.0.source_instance_id") {
		source, err := getClient(meta).ManagedMysql.Get(sourceId)
		if err != nil {
			return fmt.Errorf("error retrieving source MySQL instance [%s]: %v", sourceId, err)
		}
		if err := checkManagedMysqlRestoreSource(diff, source, diff.NewValueKnown); err != nil {
			return err
		}
	}
	configs := diff.Get("configs").(map[string]interface{})
	if !diff.NewValueKnown("configs") || len(configs) == 0 {
		return nil
	}
	return checkManagedDatabaseConfigNames(managedMysqlEngine, meta, configs)
}

func checkManagedMysqlInstanceUpdate(diff *schema.ResourceDiff, meta interface{}) error {
	if diff.HasChange("billing_mode") {
		return fmt.Errorf("`billing_mode` can not be changed after the instance is created, please contact CMC Cloud support")
	}
	if diff.HasChange("restore") && len(diff.Get("restore").([]interface{})) > 0 {
		return fmt.Errorf("`restore` is only used when the instance is created, it can be removed but not changed")
	}
	// đổi mode thì instance được tạo lại
	if old, new := diff.GetChange("cluster_size"); !diff.HasChange("mode") && diff.NewValueKnown("cluster_size") && new.(int) < old.(int) {
		return fmt.Errorf("`cluster_size` can not be decreased, the current size is %d", old.(int))
	}
	if meta == nil {
		return nil
	}
	if diff.HasChange("enable_mtls") {
		instance, err := getClient(meta).ManagedMysql.Get(diff.Id())
		if err != nil {
			return err
		}
		// api không biết giá trị thật (instance cũ được import) => chỉ ghi nhận giá trị trong .tf
		if instance.EnableMtls != nil {
			return fmt.Errorf("`enable_mtls` can not be changed after the instance is created")
		}
	}
	if !diff.HasChange("configs") || !diff.NewValueKnown("configs") {
		return nil
	}
	changed, fields, err := getManagedMysqlConfigChanges(diff, meta, diff.Id())
	if err != nil {
		return err
	}
	if names := getManagedDatabaseRestartConfigs(changed, fields); len(names) > 0 && !diff.Get("allow_config_restart").(bool) {
		return fmt.Errorf("changing `%s` restarts the nodes of the instance one by one and may interrupt connections, set `allow_config_restart = true` to confirm", strings.Join(names, "`, `"))
	}
	return nil
}

// checkManagedMysqlRestoreSource: api restore chép thông tin từ instance nguồn, nên các trường không sửa được
// phải giống instance nguồn, nếu không terraform sẽ đòi tạo lại instance ngay sau khi restore
func checkManagedMysqlRestoreSource(d managedDatabaseGetter, source gocmcapiv2.ManagedMysqlInstance, isKnown func(key string) bool) error {
	values := getManagedMysqlInstanceValues(source)
	errs := []string{}
	for _, key := range managedMysqlCreateOnlyKeys {
		if isKnown(key) && d.Get(key) != values[key] {
			errs = append(errs, fmt.Sprintf("`%s` must be `%v`", key, values[key]))
		}
	}
	if source.EnableMtls != nil && isKnown("enable_mtls") && d.Get("enable_mtls").(bool) != bool(*source.EnableMtls) {
		errs = append(errs, fmt.Sprintf("`enable_mtls` must be `%v`", bool(*source.EnableMtls)))
	}
	if isKnown("cluster_size") && d.Get("cluster_size").(int) < int(source.ClusterSize) {
		errs = append(errs, fmt.Sprintf("`cluster_size` must be at least %d", int(source.ClusterSize)))
	}
	if isKnown("volume_size") && d.Get("volume_size").(int) < int(source.VolumeSize) && !d.Get("enable_storage_autoscaling").(bool) {
		errs = append(errs, fmt.Sprintf("`volume_size` must be at least %d", int(source.VolumeSize)))
	}
	if len(errs) > 0 {
		return fmt.Errorf("the restored instance has the same settings as the source instance: %s", strings.Join(errs, "; "))
	}
	// tên miền của instance restore do hệ thống đặt, template của instance nguồn không được ghi lại
	for _, key := range []string{"proxy_domain", "config_template_id"} {
		if isKnown(key) && d.Get(key).(string) != "" {
			return fmt.Errorf("`%s` can not be set together with `restore`", key)
		}
	}
	return nil
}

// ---------------------------------------------------------------------
// CRUD
// ---------------------------------------------------------------------

func resourceManagedMysqlInstanceCreate(d *schema.ResourceData, meta interface{}) error {
	restore := getFirstManagedDatabaseRestore(d)
	var err error
	if restore != nil {
		err = restoreManagedMysqlInstance(d, meta, restore)
	} else {
		err = createManagedMysqlInstance(d, meta)
	}
	if err != nil {
		return err
	}

	timeout := d.Timeout(schema.TimeoutCreate)
	// chỉ nhận trạng thái active: nếu tạo lỗi thì status = error
	if err := waitUntilManagedDatabaseJobFinished(managedMysqlEngine, d, meta, d.Id(), timeout); err != nil {
		return fmt.Errorf("error creating MySQL instance [%s]: %v", d.Id(), err)
	}

	defer lockManagedDatabaseInstance(d.Id())()
	// các thông tin api tạo không nhận
	changed := map[string]bool{"configs": len(d.Get("configs").(map[string]interface{})) > 0}
	for _, key := range managedMysqlCidrKeys {
		changed[key] = d.Get(key).(*schema.Set).Len() > 0
	}
	instance, err := getManagedMysqlInstance(meta, d.Id())
	if err != nil {
		return fmt.Errorf("error retrieving MySQL instance [%s]: %v", d.Id(), err)
	}
	if restore != nil {
		if d.Get("tags").(*schema.Set).Len() > 0 {
			if err := setManagedMysqlTags(d, meta); err != nil {
				return err
			}
		}
		// instance restore giống instance nguồn => cập nhật các trường khác nhau
		values := getManagedMysqlInstanceValues(instance)
		for _, keys := range [][]string{managedMysqlResizeKeys, {"volume_size"}, managedMysqlAutoscalingKeys, managedMysqlBackupKeys} {
			for _, key := range keys {
				changed[key] = d.Get(key) != values[key]
			}
		}
	}
	if err := applyManagedMysqlInstanceChanges(d, meta, instance, func(key string) bool { return changed[key] }, timeout); err != nil {
		return err
	}
	return resourceManagedMysqlInstanceRead(d, meta)
}

func createManagedMysqlInstance(d *schema.ResourceData, meta interface{}) error {
	params := map[string]interface{}{
		"tags":             d.Get("tags").(*schema.Set).List(),
		"backup_rentation": d.Get("retention_max_age").(int), // tên trường của api
	}
	for _, keys := range [][]string{
		managedMysqlCreateOnlyKeys, managedMysqlResizeKeys, managedMysqlAutoscalingKeys,
		{"name", "volume_size", "enable_backup", "backup_creation_cron", "enable_pitr", "proxy_domain", "enable_mtls", "config_template_id"},
	} {
		for _, key := range keys {
			params[key] = d.Get(key)
		}
	}
	instance, err := getClient(meta).ManagedMysql.Create(params)
	if err != nil {
		return fmt.Errorf("error creating MySQL instance: %v", err)
	}
	d.SetId(instance.ID)
	return nil
}

func restoreManagedMysqlInstance(d *schema.ResourceData, meta interface{}, restore map[string]interface{}) error {
	client := getClient(meta)
	sourceId := restore["source_instance_id"].(string)
	return withManagedDatabaseInstance(managedMysqlEngine, d, meta, sourceId, d.Timeout(schema.TimeoutCreate), func() error {
		source, err := getManagedMysqlInstance(meta, sourceId)
		if err != nil {
			return fmt.Errorf("error retrieving source MySQL instance [%s]: %v", sourceId, err)
		}
		if err := checkManagedMysqlRestoreSource(d, source, func(string) bool { return true }); err != nil {
			return err
		}
		instance, err := client.ManagedMysql.Restore(sourceId, map[string]interface{}{
			"name":        d.Get("name").(string),
			"backup_name": restore["backup_name"].(string),
			"pitr_time":   restore["pitr_time"].(string),
		})
		if err != nil {
			return fmt.Errorf("error restoring MySQL instance [%s]: %v", sourceId, err)
		}
		d.SetId(instance.ID)
		return nil
	})
}

func resourceManagedMysqlInstanceRead(d *schema.ResourceData, meta interface{}) error {
	instance, err := getManagedMysqlInstance(meta, d.Id())
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving MySQL instance [%s]: %v", d.Id(), err)
	}
	for key, value := range getManagedMysqlInstanceValues(instance) {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("error setting `%s` of MySQL instance [%s]: %v", key, d.Id(), err)
		}
	}
	// api không trả về các trường này thì giữ giá trị đang có trong state
	if instance.EnableMtls != nil {
		_ = d.Set("enable_mtls", bool(*instance.EnableMtls))
	}
	if instance.LbSourceCidrs != nil {
		_ = d.Set("lb_source_cidrs", instance.LbSourceCidrs)
	}
	if instance.LbDashboardSourceCidrs != nil {
		_ = d.Set("lb_dashboard_source_cidrs", instance.LbDashboardSourceCidrs)
	}
	_ = d.Set("tags", convertTagsToSet(instance.Tags))

	// chỉ theo dõi các config có trong .tf, giữ nguyên cách viết của người dùng nếu giá trị tương đương
	current := d.Get("configs").(map[string]interface{})
	if len(current) == 0 {
		return nil
	}
	fields, err := getManagedMysqlConfigFields(meta, instance)
	if err != nil {
		return err
	}
	if fields != nil {
		configs := map[string]interface{}{}
		for name, value := range current {
			configs[name] = value
			if field, ok := fields[name]; ok && !sameManagedDatabaseConfigValue(field, string(field.Current), value.(string)) {
				configs[name] = string(field.Current)
			}
		}
		_ = d.Set("configs", configs)
	}
	return nil
}

func resourceManagedMysqlInstanceUpdate(d *schema.ResourceData, meta interface{}) error {
	timeout := d.Timeout(schema.TimeoutUpdate)
	err := withManagedDatabaseInstance(managedMysqlEngine, d, meta, d.Id(), timeout, func() error {
		if d.HasChange("tags") {
			if err := setManagedMysqlTags(d, meta); err != nil {
				return err
			}
		}
		instance, err := getManagedMysqlInstance(meta, d.Id())
		if err != nil {
			return err
		}
		return applyManagedMysqlInstanceChanges(d, meta, instance, d.HasChange, timeout)
	})
	if err != nil {
		return fmt.Errorf("error updating MySQL instance [%s]: %v", d.Id(), err)
	}
	return resourceManagedMysqlInstanceRead(d, meta)
}

func setManagedMysqlTags(d *schema.ResourceData, meta interface{}) error {
	if err := getClient(meta).ManagedMysql.SetTags(d.Id(), d.Get("tags").(*schema.Set).List()); err != nil {
		return fmt.Errorf("error setting tags of MySQL instance [%s]: %v", d.Id(), err)
	}
	return nil
}

// applyManagedMysqlInstanceChanges gọi các api cập nhật ứng với những trường đã thay đổi, instance là giá trị hiện tại
func applyManagedMysqlInstanceChanges(d *schema.ResourceData, meta interface{}, instance gocmcapiv2.ManagedMysqlInstance, isChanged func(key string) bool, timeout time.Duration) error {
	service := getClient(meta).ManagedMysql
	id := d.Id()
	anyChanged := func(keys []string) bool {
		for _, key := range keys {
			if isChanged(key) {
				return true
			}
		}
		return false
	}
	run := func(what string, err error) error {
		if err == nil {
			err = waitUntilManagedDatabaseJobFinished(managedMysqlEngine, d, meta, id, timeout)
		}
		if err != nil {
			return fmt.Errorf("error when %s of MySQL instance [%s]: %v", what, id, err)
		}
		return nil
	}

	resize := func() error {
		currentSize, volumeSize := int(instance.VolumeSize), int(instance.VolumeSize)
		// ổ đĩa đã được autoscaling tăng lớn hơn giá trị trong .tf thì giữ nguyên
		if size := d.Get("volume_size").(int); isChanged("volume_size") && !(size < currentSize && d.Get("enable_storage_autoscaling").(bool)) {
			volumeSize = size
		}
		if volumeSize != currentSize && volumeSize <= managedMysqlMaxOnlineVolumeSize {
			if err := run("resizing volume", service.ResizeVolume(id, volumeSize)); err != nil {
				return err
			}
			currentSize = volumeSize
		}
		if !anyChanged(managedMysqlResizeKeys) && volumeSize == currentSize {
			return nil
		}
		return run("resizing", service.Resize(id, map[string]interface{}{
			"flavor_id":    d.Get("flavor_id").(string),
			"cluster_size": d.Get("cluster_size").(int),
			"volume_size":  volumeSize,
		}))
	}
	updateConfigs := func() error {
		if !isChanged("configs") {
			return nil
		}
		configs, _, err := getManagedMysqlConfigChanges(d, meta, id)
		if err != nil {
			return fmt.Errorf("error when updating configs of MySQL instance [%s]: %v", id, err)
		}
		if len(configs) == 0 {
			return nil
		}
		return run("updating configs", service.UpdateConfig(id, configs))
	}

	// giới hạn của các config bộ nhớ phụ thuộc RAM: tăng RAM trước khi tăng config, giảm config trước khi giảm RAM
	steps := []func() error{resize, updateConfigs}
	if isChanged("flavor_id") {
		ram, err := getManagedDatabaseFlavorRAM(managedMysqlEngine, meta, d.Get("flavor_id").(string))
		if err != nil {
			return err
		}
		if ram < int(instance.RAM) {
			steps = []func() error{updateConfigs, resize}
		}
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	if anyChanged(managedMysqlAutoscalingKeys) {
		params := map[string]interface{}{}
		for _, key := range managedMysqlAutoscalingKeys {
			params[key] = d.Get(key)
		}
		if err := run("updating storage autoscaling", service.UpdateStorageAutoscaling(id, params)); err != nil {
			return err
		}
	}
	if anyChanged(managedMysqlBackupKeys) {
		if err := run("updating backup policy", service.UpdateBackupPolicy(id, map[string]interface{}{
			"enable_backup":        d.Get("enable_backup").(bool),
			"backup_creation_cron": d.Get("backup_creation_cron").(string),
			"backup_rentation":     d.Get("retention_max_age").(int),
			"enable_pitr":          d.Get("enable_pitr").(bool),
		})); err != nil {
			return err
		}
	}
	if anyChanged(managedMysqlCidrKeys) {
		// api ghi đè cả 2 danh sách => luôn gửi đủ
		params := map[string]interface{}{}
		for _, key := range managedMysqlCidrKeys {
			params[key] = getStringArrayFromTypeSet(d.Get(key).(*schema.Set))
		}
		if err := run("updating access CIDRs", service.UpdateAccessCidrs(id, params)); err != nil {
			return err
		}
	}
	return nil
}

func resourceManagedMysqlInstanceImport(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	_ = d.Set("allow_config_restart", false)
	err := resourceManagedMysqlInstanceRead(d, meta)
	return []*schema.ResourceData{d}, err
}
