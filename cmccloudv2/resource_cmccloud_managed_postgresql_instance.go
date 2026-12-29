package cmccloudv2

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func resourceManagedPostgresqlInstance() *schema.Resource {
	return &schema.Resource{
		Description: "Manages an instance of the PostgreSQL service (`cmccloudv2_managed_postgresql_*`). The older `cmccloudv2_postgres_*` resources belong to a different service and can not be used with this one",
		Create:      resourceManagedPostgresqlInstanceCreate,
		Read:        resourceManagedPostgresqlInstanceRead,
		Update:      resourceManagedPostgresqlInstanceUpdate,
		Delete:      resourceManagedPostgresqlInstanceDelete,
		Importer: &schema.ResourceImporter{
			State: resourceManagedPostgresqlInstanceImport,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(120 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(30 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedPostgresqlInstanceSchema(),
		CustomizeDiff: customizeManagedPostgresqlInstanceDiff,
	}
}

// các trường chỉ đặt được khi tạo, instance restore luôn giống instance nguồn
var managedPostgresqlCreateOnlyKeys = []string{
	"billing_mode", "version", "deployment_model", "lb_subnet_id", "enable_lb_internal", "enable_pitr",
	"enable_timescale", "enable_audit", "enable_log_connections", "enable_log_disconnections",
	"mtls", "storage_encryption", "config_template_id",
}

var managedPostgresqlAutoscalingKeys = []string{
	"enable_storage_autoscaling", "storage_autoscaling_threshold", "storage_autoscaling_increment", "storage_autoscaling_max",
	"enable_wal_storage_autoscaling", "wal_storage_autoscaling_threshold", "wal_storage_autoscaling_increment", "wal_storage_autoscaling_max",
}

var managedPostgresqlBackupKeys = []string{"enable_backup", "backup_creation_cron", "retention_max_age"}

var managedPostgresqlSettingKeys = []string{
	"statement_timeout", "lock_timeout", "idle_in_transaction_session_timeout", "log_min_duration_statement",
	"work_mem", "maintenance_work_mem",
}

// các trường không khai báo thì hệ thống tự chọn giá trị
var managedPostgresqlServiceDefaultKeys = map[string]bool{"work_mem": true, "maintenance_work_mem": true, "max_connections": true}

// *schema.ResourceData hoặc *schema.ResourceDiff
type managedPostgresqlGetter interface {
	Get(key string) interface{}
}

// getManagedPostgresqlInstanceValues chuyển dữ liệu của api sang các trường trong schema
func getManagedPostgresqlInstanceValues(c gocmcapiv2.ManagedPostgresqlInstance) map[string]interface{} {
	mtls := c.Mtls
	if mtls == "" {
		mtls = "none"
	}
	return map[string]interface{}{
		"name":                                c.Name,
		"billing_mode":                        c.BillingMode,
		"version":                             c.Version,
		"deployment_model":                    c.DeploymentModel,
		"flavor_id":                           c.FlavorID,
		"lb_subnet_id":                        c.LbSubnetID,
		"enable_lb_internal":                  bool(c.EnableLbInternal),
		"volume_size":                         int(c.VolumeSize),
		"wal_storage_size":                    int(c.WalStorageSize),
		"enable_storage_autoscaling":          bool(c.EnableStorageAutoscaling),
		"storage_autoscaling_threshold":       int(c.StorageAutoscalingThreshold),
		"storage_autoscaling_increment":       int(c.StorageAutoscalingIncrement),
		"storage_autoscaling_max":             int(c.StorageAutoscalingMax),
		"enable_wal_storage_autoscaling":      bool(c.EnableWalStorageAutoscaling),
		"wal_storage_autoscaling_threshold":   int(c.WalStorageAutoscalingThreshold),
		"wal_storage_autoscaling_increment":   int(c.WalStorageAutoscalingIncrement),
		"wal_storage_autoscaling_max":         int(c.WalStorageAutoscalingMax),
		"enable_backup":                       bool(c.EnableBackup),
		"backup_creation_cron":                c.BackupCreationCron,
		"retention_max_age":                   int(c.RetentionMaxAge),
		"enable_pitr":                         bool(c.EnablePitr),
		"enable_timescale":                    bool(c.EnableTimescale),
		"enable_audit":                        bool(c.EnableAudit),
		"enable_log_connections":              bool(c.EnableLogConnections),
		"enable_log_disconnections":           bool(c.EnableLogDisconnections),
		"mtls":                                mtls,
		"storage_encryption":                  bool(c.StorageEncryption),
		"readwrite_domain":                    c.ReadwriteDomain,
		"readonly_domain":                     c.ReadonlyDomain,
		"statement_timeout":                   int(c.StatementTimeout),
		"lock_timeout":                        int(c.LockTimeout),
		"idle_in_transaction_session_timeout": int(c.IdleInTransactionSessionTimeout),
		"log_min_duration_statement":          int(c.LogMinDurationStatement),
		"work_mem":                            int(c.WorkMem),
		"maintenance_work_mem":                int(c.MaintenanceWorkMem),
		"max_connections":                     int(c.MaxConnections),
		"config_template_id":                  c.ConfigTemplateID,
		"readwrite_ip":                        c.ReadwriteIP,
		"readonly_ip":                         c.ReadonlyIP,
		"status":                              c.Status,
		"created_at":                          c.Created,
	}
}

// ---------------------------------------------------------------------
// Kiểm tra ở bước plan
// ---------------------------------------------------------------------

func customizeManagedPostgresqlInstanceDiff(diff *schema.ResourceDiff, meta interface{}) error {
	for _, name := range managedPostgresqlDedicatedConfigs {
		if _, ok := diff.Get("configs").(map[string]interface{})[name]; ok {
			return fmt.Errorf("`%s` must be set by the argument with the same name, not in `configs`", name)
		}
	}
	for _, keys := range [][2]string{{"volume_size", "storage_autoscaling_max"}, {"wal_storage_size", "wal_storage_autoscaling_max"}} {
		if diff.NewValueKnown(keys[0]) && diff.NewValueKnown(keys[1]) && diff.Get(keys[0]).(int) > diff.Get(keys[1]).(int) {
			return fmt.Errorf("`%s` must not be greater than `%s`", keys[0], keys[1])
		}
	}
	if diff.Id() == "" {
		return checkManagedPostgresqlInstanceCreate(diff, meta)
	}
	return checkManagedPostgresqlInstanceUpdate(diff, meta)
}

func checkManagedPostgresqlInstanceCreate(diff *schema.ResourceDiff, meta interface{}) error {
	restore := getFirstManagedPostgresqlRestore(diff)
	if restore == nil {
		if diff.NewValueKnown("admin_password") && diff.Get("admin_password").(string) == "" {
			return fmt.Errorf("`admin_password` is required unless `restore` is set")
		}
		// instance restore dùng version của instance nguồn, có thể không còn trong danh sách
		if meta != nil && diff.NewValueKnown("version") {
			if err := checkManagedPostgresqlVersion(getClient(meta), diff.Get("version").(string)); err != nil {
				return err
			}
		}
	} else if diff.NewValueKnown("restore.0.backup_name") && diff.NewValueKnown("restore.0.pitr_time") {
		if (restore["backup_name"].(string) == "") == (restore["pitr_time"].(string) == "") {
			return fmt.Errorf("exactly one of `backup_name` and `pitr_time` must be set in `restore`")
		}
		if sourceId := restore["source_instance_id"].(string); meta != nil && sourceId != "" && diff.NewValueKnown("restore.0.source_instance_id") {
			source, err := getClient(meta).ManagedPostgresql.Get(sourceId)
			if err != nil {
				return fmt.Errorf("error retrieving source PostgreSQL instance [%s]: %v", sourceId, err)
			}
			if err := checkManagedPostgresqlRestoreSource(diff, source, diff.NewValueKnown); err != nil {
				return err
			}
		}
	}

	// báo lỗi config sớm, thay vì sau khi đã tạo xong instance
	configs := diff.Get("configs").(map[string]interface{})
	if meta == nil || !diff.NewValueKnown("configs") || len(configs) == 0 {
		return nil
	}
	options, err := getClient(meta).ManagedPostgresql.GetConfigOptions()
	if err != nil {
		return fmt.Errorf("error reading the list of supported configs: %v", err)
	}
	fields := indexManagedPostgresqlFields(options)
	for name := range configs {
		field, ok := fields[name]
		if !ok {
			return fmt.Errorf("config `%s` is not supported", name)
		}
		if field.IsBootstrap() {
			return fmt.Errorf("config `%s` can only be set when the instance is created, please set it in a configuration template", name)
		}
	}
	return nil
}

func checkManagedPostgresqlVersion(client *gocmcapiv2.Client, version string) error {
	versions, err := client.ManagedPostgresql.ListVersions()
	if err != nil {
		return fmt.Errorf("error reading the list of PostgreSQL versions: %v", err)
	}
	available := []string{}
	for _, item := range versions {
		if item.ID == version {
			return nil
		}
		available = append(available, item.ID)
	}
	return fmt.Errorf("version `%s` is not supported, available versions: %s", version, strings.Join(available, ", "))
}

func checkManagedPostgresqlInstanceUpdate(diff *schema.ResourceDiff, meta interface{}) error {
	if diff.HasChange("billing_mode") {
		return fmt.Errorf("`billing_mode` can not be changed after the instance is created, please contact CMC Cloud support")
	}
	// instance được import hoặc restore chưa có mật khẩu trong state
	if old, _ := diff.GetChange("admin_password"); old.(string) != "" && diff.HasChange("admin_password") {
		return fmt.Errorf("`admin_password` can not be changed after the instance is created")
	}
	if diff.HasChange("restore") && len(diff.Get("restore").([]interface{})) > 0 {
		return fmt.Errorf("`restore` is only used when the instance is created, it can be removed but not changed")
	}
	for key, enableKey := range map[string]string{"volume_size": "enable_storage_autoscaling", "wal_storage_size": "enable_wal_storage_autoscaling"} {
		// đang bật autoscaling thì thay đổi này đã được bỏ qua ở DiffSuppressFunc, nhưng ResourceDiff vẫn trả về giá trị trong .tf
		if old, new := diff.GetChange(key); diff.NewValueKnown(key) && new.(int) < old.(int) && !diff.Get(enableKey).(bool) {
			return fmt.Errorf("`%s` can not be decreased, the current size is %d GB", key, old.(int))
		}
	}

	if meta == nil || !(diff.HasChange("configs") || diff.HasChange("max_connections")) || !diff.NewValueKnown("configs") || !diff.NewValueKnown("max_connections") {
		return nil
	}
	_, fields, err := getManagedPostgresqlInstance(getClient(meta), diff.Id())
	if err != nil {
		return err
	}
	changed, err := getManagedPostgresqlConfigChanges(diff, fields)
	if err != nil {
		return err
	}
	if names := getManagedPostgresqlRestartConfigs(changed, fields); len(names) > 0 && !diff.Get("allow_config_restart").(bool) {
		return fmt.Errorf("changing `%s` restarts the nodes of the instance one by one and may interrupt connections, set `allow_config_restart = true` to confirm", strings.Join(names, "`, `"))
	}
	return nil
}

func getFirstManagedPostgresqlRestore(d managedPostgresqlGetter) map[string]interface{} {
	items := d.Get("restore").([]interface{})
	if len(items) == 0 || items[0] == nil {
		return nil
	}
	return items[0].(map[string]interface{})
}

// getManagedPostgresqlConfigChanges trả về các config (gồm cả max_connections) cần gửi lên api Configuration
func getManagedPostgresqlConfigChanges(d managedPostgresqlGetter, fields managedPostgresqlFields) (map[string]interface{}, error) {
	desired := map[string]interface{}{}
	for name, value := range d.Get("configs").(map[string]interface{}) {
		desired[name] = value
	}
	if maxConnections := d.Get("max_connections").(int); maxConnections > 0 {
		desired["max_connections"] = fmt.Sprint(maxConnections)
	}
	if len(desired) == 0 {
		return desired, nil
	}
	if fields == nil {
		return nil, fmt.Errorf("this instance does not support configuration update")
	}
	return getChangedManagedPostgresqlConfigs(desired, fields)
}

// checkManagedPostgresqlRestoreSource: api restore chép toàn bộ thông tin từ instance nguồn, nên các trường không sửa được
// phải giống instance nguồn, nếu không terraform sẽ đòi tạo lại instance ngay sau khi restore
func checkManagedPostgresqlRestoreSource(d managedPostgresqlGetter, source gocmcapiv2.ManagedPostgresqlInstance, isKnown func(key string) bool) error {
	values := getManagedPostgresqlInstanceValues(source)
	errs := []string{}
	for _, key := range managedPostgresqlCreateOnlyKeys {
		if isKnown(key) && d.Get(key) != values[key] {
			errs = append(errs, fmt.Sprintf("`%s` must be `%v`", key, values[key]))
		}
	}
	name := d.Get("name").(string)
	for key, value := range map[string]string{"readwrite_domain": name + "-rw.internal", "readonly_domain": name + "-ro.internal"} {
		if domain := d.Get(key).(string); isKnown(key) && domain != "" && domain != value {
			errs = append(errs, fmt.Sprintf("`%s` must be `%s`", key, value))
		}
	}
	for key, enableKey := range map[string]string{"volume_size": "enable_storage_autoscaling", "wal_storage_size": "enable_wal_storage_autoscaling"} {
		if isKnown(key) && d.Get(key).(int) < values[key].(int) && !d.Get(enableKey).(bool) {
			errs = append(errs, fmt.Sprintf("`%s` must be at least %d", key, values[key]))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("the restored instance has the same settings as the source instance: %s", strings.Join(errs, "; "))
	}
	return nil
}

// ---------------------------------------------------------------------
// CRUD
// ---------------------------------------------------------------------

func resourceManagedPostgresqlInstanceCreate(d *schema.ResourceData, meta interface{}) error {
	restore := getFirstManagedPostgresqlRestore(d)
	var err error
	if restore != nil {
		err = restoreManagedPostgresqlInstance(d, meta, restore)
	} else {
		err = createManagedPostgresqlInstance(d, meta)
	}
	if err != nil {
		return err
	}

	// chỉ nhận trạng thái active: nếu tạo lỗi thì status = error
	if err := waitUntilManagedPostgresqlJobFinished(d, meta, d.Id(), d.Timeout(schema.TimeoutCreate)); err != nil {
		return fmt.Errorf("error creating PostgreSQL instance [%s]: %v", d.Id(), err)
	}

	defer lockManagedPostgresqlInstance(d.Id())()
	if restore != nil {
		if tags := d.Get("tags").(*schema.Set).List(); len(tags) > 0 {
			if err := setManagedPostgresqlTags(d, meta); err != nil {
				return err
			}
		}
	}
	// cấu hình trong template được ưu tiên hơn giá trị gửi lên khi tạo, instance restore thì giống instance nguồn
	// => so sánh với giá trị thật của instance rồi cập nhật các trường khác nhau
	hasConfigs := len(d.Get("configs").(map[string]interface{})) > 0
	if restore != nil || hasConfigs || d.Get("config_template_id").(string) != "" {
		instance, fields, err := getManagedPostgresqlInstance(getClient(meta), d.Id())
		if err != nil {
			return fmt.Errorf("error retrieving PostgreSQL instance [%s]: %v", d.Id(), err)
		}
		values := getManagedPostgresqlInstanceValues(instance)
		keys := managedPostgresqlSettingKeys
		if restore != nil {
			keys = append(append(append([]string{"flavor_id", "volume_size", "wal_storage_size"}, managedPostgresqlAutoscalingKeys...), managedPostgresqlBackupKeys...), keys...)
		}
		changed := map[string]bool{"configs": hasConfigs, "max_connections": d.Get("max_connections").(int) > 0 && d.Get("max_connections") != values["max_connections"]}
		for _, key := range keys {
			if managedPostgresqlServiceDefaultKeys[key] && d.Get(key).(int) == 0 {
				continue
			}
			changed[key] = d.Get(key) != values[key]
		}
		if err := applyManagedPostgresqlInstanceChanges(d, meta, instance, fields, func(key string) bool { return changed[key] }, d.Timeout(schema.TimeoutCreate)); err != nil {
			return err
		}
	}
	return resourceManagedPostgresqlInstanceRead(d, meta)
}

func createManagedPostgresqlInstance(d *schema.ResourceData, meta interface{}) error {
	params := map[string]interface{}{
		"name":              d.Get("name").(string),
		"flavor_id":         d.Get("flavor_id").(string),
		"admin_password":    d.Get("admin_password").(string),
		"volume_size":       d.Get("volume_size").(int),
		"wal_storage_size":  d.Get("wal_storage_size").(int),
		"readwrite_domain":  d.Get("readwrite_domain").(string),
		"readonly_domain":   d.Get("readonly_domain").(string),
		"tags":              d.Get("tags").(*schema.Set).List(),
		"rentation_max_age": d.Get("retention_max_age").(int), // tên trường của api
	}
	for _, keys := range [][]string{managedPostgresqlCreateOnlyKeys, managedPostgresqlAutoscalingKeys, {"enable_backup", "backup_creation_cron"}, managedPostgresqlSettingKeys, {"max_connections"}} {
		for _, key := range keys {
			params[key] = d.Get(key)
		}
	}
	for key := range managedPostgresqlServiceDefaultKeys {
		if params[key].(int) == 0 {
			delete(params, key)
		}
	}
	instance, err := getClient(meta).ManagedPostgresql.Create(params)
	if err != nil {
		return fmt.Errorf("error creating PostgreSQL instance: %v", err)
	}
	d.SetId(instance.ID)
	return nil
}

func restoreManagedPostgresqlInstance(d *schema.ResourceData, meta interface{}, restore map[string]interface{}) error {
	client := getClient(meta)
	sourceId := restore["source_instance_id"].(string)
	return withManagedPostgresqlInstance(d, meta, sourceId, d.Timeout(schema.TimeoutCreate), func() error {
		source, _, err := getManagedPostgresqlInstance(client, sourceId)
		if err != nil {
			return fmt.Errorf("error retrieving source PostgreSQL instance [%s]: %v", sourceId, err)
		}
		if err := checkManagedPostgresqlRestoreSource(d, source, func(string) bool { return true }); err != nil {
			return err
		}
		instance, err := client.ManagedPostgresql.Restore(sourceId, map[string]interface{}{
			"new_name":    d.Get("name").(string),
			"backup_name": restore["backup_name"].(string),
			"pitr_time":   restore["pitr_time"].(string),
		})
		if err != nil {
			return fmt.Errorf("error restoring PostgreSQL instance [%s]: %v", sourceId, err)
		}
		d.SetId(instance.ID)
		return nil
	})
}

func resourceManagedPostgresqlInstanceRead(d *schema.ResourceData, meta interface{}) error {
	instance, fields, err := getManagedPostgresqlInstance(getClient(meta), d.Id())
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL instance [%s]: %v", d.Id(), err)
	}
	for key, value := range getManagedPostgresqlInstanceValues(instance) {
		if err := d.Set(key, value); err != nil {
			return fmt.Errorf("error setting `%s` of PostgreSQL instance [%s]: %v", key, d.Id(), err)
		}
	}
	_ = d.Set("tags", convertTagsToSet(instance.Tags))

	// chỉ theo dõi các config có trong .tf, giữ nguyên cách viết của người dùng nếu giá trị tương đương
	if fields != nil {
		configs := map[string]interface{}{}
		for name, value := range d.Get("configs").(map[string]interface{}) {
			configs[name] = value
			if field, ok := fields[name]; ok && !sameManagedPostgresqlConfigValue(field, string(field.Current), value.(string)) {
				configs[name] = string(field.Current)
			}
		}
		_ = d.Set("configs", configs)
	}
	return nil
}

func resourceManagedPostgresqlInstanceUpdate(d *schema.ResourceData, meta interface{}) error {
	timeout := d.Timeout(schema.TimeoutUpdate)
	err := withManagedPostgresqlInstance(d, meta, d.Id(), timeout, func() error {
		if d.HasChange("tags") {
			if err := setManagedPostgresqlTags(d, meta); err != nil {
				return err
			}
		}
		instance, fields, err := getManagedPostgresqlInstance(getClient(meta), d.Id())
		if err != nil {
			return err
		}
		return applyManagedPostgresqlInstanceChanges(d, meta, instance, fields, d.HasChange, timeout)
	})
	if err != nil {
		return fmt.Errorf("error updating PostgreSQL instance [%s]: %v", d.Id(), err)
	}
	return resourceManagedPostgresqlInstanceRead(d, meta)
}

func setManagedPostgresqlTags(d *schema.ResourceData, meta interface{}) error {
	if err := getClient(meta).ManagedPostgresql.SetTags(d.Id(), d.Get("tags").(*schema.Set).List()); err != nil {
		return fmt.Errorf("error setting tags of PostgreSQL instance [%s]: %v", d.Id(), err)
	}
	return nil
}

// applyManagedPostgresqlInstanceChanges gọi các api cập nhật ứng với những trường đã thay đổi.
// instance, fields là giá trị hiện tại của instance
func applyManagedPostgresqlInstanceChanges(d *schema.ResourceData, meta interface{}, instance gocmcapiv2.ManagedPostgresqlInstance, fields managedPostgresqlFields, isChanged func(key string) bool, timeout time.Duration) error {
	client := getClient(meta)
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
			err = waitUntilManagedPostgresqlJobFinished(d, meta, id, timeout)
		}
		if err != nil {
			return fmt.Errorf("error when %s of PostgreSQL instance [%s]: %v", what, id, err)
		}
		return nil
	}

	resizeFlavor := func() error {
		if !isChanged("flavor_id") {
			return nil
		}
		return run("changing flavor", client.ManagedPostgresql.Resize(id, d.Get("flavor_id").(string)))
	}
	updateSettings := func() error {
		if !anyChanged(managedPostgresqlSettingKeys) {
			return nil
		}
		// api ghi đè tất cả các trường => luôn gửi đủ
		params := map[string]interface{}{}
		for _, key := range managedPostgresqlSettingKeys {
			params[key] = d.Get(key)
		}
		if params["work_mem"].(int) == 0 {
			params["work_mem"] = int(instance.WorkMem)
		}
		if params["maintenance_work_mem"].(int) == 0 {
			params["maintenance_work_mem"] = int(instance.MaintenanceWorkMem)
		}
		return run("updating settings", client.ManagedPostgresql.UpdateSettings(id, params))
	}
	updateConfigs := func() error {
		if !anyChanged([]string{"configs", "max_connections"}) {
			return nil
		}
		configs, err := getManagedPostgresqlConfigChanges(d, fields)
		if err != nil {
			return fmt.Errorf("error when updating configs of PostgreSQL instance [%s]: %v", id, err)
		}
		if len(configs) == 0 {
			return nil
		}
		return run("updating configs", client.ManagedPostgresql.UpdateConfig(id, configs))
	}

	// giới hạn của work_mem = 25% RAM / max_connections: thao tác nào nới giới hạn thì làm trước
	parameterSteps := []func() error{updateSettings, updateConfigs}
	if isChanged("max_connections") && d.Get("max_connections").(int) < int(instance.MaxConnections) {
		parameterSteps = []func() error{updateConfigs, updateSettings}
	}
	steps := append([]func() error{resizeFlavor}, parameterSteps...)
	if isChanged("flavor_id") {
		ram, err := getManagedPostgresqlFlavorRAM(client, d.Get("flavor_id").(string))
		if err != nil {
			return err
		}
		if ram < int(instance.RAM) {
			steps = append(parameterSteps, resizeFlavor)
		}
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	if isChanged("volume_size") || isChanged("wal_storage_size") {
		// ổ đĩa có thể đã được autoscaling tăng lớn hơn giá trị trong .tf
		volumeSize := maxInt(d.Get("volume_size").(int), int(instance.VolumeSize))
		walStorageSize := maxInt(d.Get("wal_storage_size").(int), int(instance.WalStorageSize))
		if volumeSize != int(instance.VolumeSize) || walStorageSize != int(instance.WalStorageSize) {
			if err := run("resizing volumes", client.ManagedPostgresql.ResizeVolume(id, volumeSize, walStorageSize)); err != nil {
				return err
			}
		}
	}

	if anyChanged(managedPostgresqlAutoscalingKeys) {
		params := map[string]interface{}{}
		for _, key := range managedPostgresqlAutoscalingKeys {
			params[key] = d.Get(key)
		}
		if err := run("updating storage autoscaling", client.ManagedPostgresql.UpdateStorageAutoscaling(id, params)); err != nil {
			return err
		}
	}

	if anyChanged(managedPostgresqlBackupKeys) {
		if err := run("updating backup policy", client.ManagedPostgresql.UpdateBackupPolicy(id, map[string]interface{}{
			"enable_backup":        d.Get("enable_backup").(bool),
			"backup_creation_cron": d.Get("backup_creation_cron").(string),
			"rentation_max_age":    d.Get("retention_max_age").(int),
		})); err != nil {
			return err
		}
	}
	return nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func getManagedPostgresqlFlavorRAM(client *gocmcapiv2.Client, id string) (int, error) {
	flavors, err := client.ManagedPostgresql.ListFlavors()
	if err != nil {
		return 0, fmt.Errorf("error getting PostgreSQL flavors: %v", err)
	}
	for _, flavor := range flavors {
		if flavor.ID == id {
			return int(flavor.RAM), nil
		}
	}
	return 0, fmt.Errorf("invalid PostgreSQL flavor id [%s]", id)
}

func resourceManagedPostgresqlInstanceDelete(d *schema.ResourceData, meta interface{}) error {
	defer lockManagedPostgresqlInstance(d.Id())()
	client := getClient(meta)
	if err := client.ManagedPostgresql.Delete(d.Id()); err != nil {
		if errors.Is(err, gocmcapiv2.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("error deleting PostgreSQL instance [%s]: %v", d.Id(), err)
	}
	_, err := waitUntilResourceDeleted(d, meta, WaitConf{
		Delay:      managedPostgresqlWaitDelay,
		MinTimeout: managedPostgresqlWaitPoll,
	}, func(id string) (any, error) {
		instance, err := client.ManagedPostgresql.Get(id)
		if err == nil && instance.TaskState == "" && strings.EqualFold(instance.Status, "error_deleting") {
			err = fmt.Errorf("the instance can not be deleted, status = %s %s", instance.Status, instance.TaskError)
		}
		return instance, err
	})
	if err != nil {
		return fmt.Errorf("error deleting PostgreSQL instance [%s]: %v", d.Id(), err)
	}
	return nil
}

func resourceManagedPostgresqlInstanceImport(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	_ = d.Set("allow_config_restart", false)
	err := resourceManagedPostgresqlInstanceRead(d, meta)
	return []*schema.ResourceData{d}, err
}
