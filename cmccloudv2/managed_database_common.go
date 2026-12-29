package cmccloudv2

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

// managedDatabaseEngine mô tả một dịch vụ managed database, dùng cho các resource có chung cách xử lý
type managedDatabaseEngine struct {
	label        string // tên dịch vụ trong mô tả và thông báo lỗi
	prefix       string // phần đầu của tên resource
	backupFields map[string]string
	service      func(meta interface{}) gocmcapiv2.ManagedDatabaseService
}

var managedPostgresqlEngine = managedDatabaseEngine{
	label:        "PostgreSQL",
	prefix:       "cmccloudv2_managed_postgresql",
	backupFields: map[string]string{"start_time": "Time when the backup started", "end_time": "Time when the backup finished"},
	service: func(meta interface{}) gocmcapiv2.ManagedDatabaseService {
		return getClient(meta).ManagedPostgresql
	},
}

var managedMysqlEngine = managedDatabaseEngine{
	label:        "MySQL",
	prefix:       "cmccloudv2_managed_mysql",
	backupFields: map[string]string{"created_at": "Created time"},
	service: func(meta interface{}) gocmcapiv2.ManagedDatabaseService {
		return getClient(meta).ManagedMysql
	},
}

func (engine managedDatabaseEngine) crud(f func(managedDatabaseEngine, *schema.ResourceData, interface{}) error) func(*schema.ResourceData, interface{}) error {
	return func(d *schema.ResourceData, meta interface{}) error {
		return f(engine, d, meta)
	}
}

// *schema.ResourceData hoặc *schema.ResourceDiff
type managedDatabaseGetter interface {
	Get(key string) interface{}
}

// thời gian chờ giữa các lần kiểm tra trạng thái instance
var (
	managedDatabaseWaitDelay = 10 * time.Second
	managedDatabaseWaitPoll  = 20 * time.Second
)

// backend từ chối mọi thay đổi khi instance đang có job chạy, trong khi terraform xử lý song song
// nhiều resource của cùng 1 instance => mỗi instance chỉ cho chạy 1 thao tác tại 1 thời điểm
var managedDatabaseLocks sync.Map

func lockManagedDatabaseInstance(id string) func() {
	value, _ := managedDatabaseLocks.LoadOrStore(id, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

// withManagedDatabaseInstance giữ khóa của instance, chờ các job đang chạy xong rồi mới gọi action
func withManagedDatabaseInstance(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration, action func() error) error {
	defer lockManagedDatabaseInstance(instanceId)()
	if err := waitUntilManagedDatabaseInstanceIdle(engine, d, meta, instanceId, timeout); err != nil {
		return err
	}
	return action()
}

// waitUntilManagedDatabaseInstanceIdle chờ instance không còn job nào, không quan tâm job đó thành công hay không
func waitUntilManagedDatabaseInstanceIdle(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration) error {
	state, err := engine.service(meta).GetState(instanceId)
	if err != nil {
		return err
	}
	if managedDatabaseJobState(state) == "done" {
		return nil
	}
	_, err = waitManagedDatabaseInstance(engine, d, meta, instanceId, timeout, nil)
	return err
}

// waitUntilManagedDatabaseJobFinished chờ job vừa gửi hoàn thành, trả về lỗi nếu job đó thất bại
func waitUntilManagedDatabaseJobFinished(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration) error {
	state, err := waitManagedDatabaseInstance(engine, d, meta, instanceId, timeout, []string{"error"})
	if err != nil {
		return err
	}
	if state.TaskError != "" {
		return errors.New(state.TaskError)
	}
	return nil
}

func waitManagedDatabaseInstance(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration, errorStatus []string) (gocmcapiv2.ManagedDatabaseState, error) {
	var last gocmcapiv2.ManagedDatabaseState
	_, err := waitUntilResourceIdStatusChanged(instanceId, d, meta, []string{"done", "error"}, errorStatus, WaitConf{
		Timeout:    timeout,
		Delay:      managedDatabaseWaitDelay,
		MinTimeout: managedDatabaseWaitPoll,
	}, func(id string) (any, error) {
		state, err := engine.service(meta).GetState(id)
		if err == nil {
			last = state
		}
		return state, err
	}, func(obj interface{}) string {
		return managedDatabaseJobState(obj.(gocmcapiv2.ManagedDatabaseState))
	})
	if err != nil && last.TaskError != "" {
		err = fmt.Errorf("%v: %s", err, last.TaskError)
	}
	return last, err
}

func managedDatabaseJobState(state gocmcapiv2.ManagedDatabaseState) string {
	switch {
	case state.TaskState != "" || strings.EqualFold(state.Status, "creating"):
		return "processing"
	case strings.EqualFold(state.Status, "error"):
		return "error"
	default:
		return "done"
	}
}

// deleteManagedDatabaseInstance xóa instance và chờ tới khi xóa xong
func deleteManagedDatabaseInstance(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	defer lockManagedDatabaseInstance(d.Id())()
	service := engine.service(meta)
	if err := service.Delete(d.Id()); err != nil {
		if errors.Is(err, gocmcapiv2.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("error deleting %s instance [%s]: %v", engine.label, d.Id(), err)
	}
	_, err := waitUntilResourceDeleted(d, meta, WaitConf{
		Delay:      managedDatabaseWaitDelay,
		MinTimeout: managedDatabaseWaitPoll,
	}, func(id string) (any, error) {
		state, err := service.GetState(id)
		if err == nil && state.TaskState == "" && strings.EqualFold(state.Status, "error_deleting") {
			err = fmt.Errorf("the instance can not be deleted, status = %s %s", state.Status, state.TaskError)
		}
		return state, err
	})
	if err != nil {
		return fmt.Errorf("error deleting %s instance [%s]: %v", engine.label, d.Id(), err)
	}
	return nil
}

func getFirstManagedDatabaseRestore(d managedDatabaseGetter) map[string]interface{} {
	items := d.Get("restore").([]interface{})
	if len(items) == 0 || items[0] == nil {
		return nil
	}
	return items[0].(map[string]interface{})
}

func checkManagedDatabaseVersion(engine managedDatabaseEngine, meta interface{}, version string) error {
	versions, err := engine.service(meta).ListVersions()
	if err != nil {
		return fmt.Errorf("error reading the list of %s versions: %v", engine.label, err)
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

func getManagedDatabaseFlavorRAM(engine managedDatabaseEngine, meta interface{}, id string) (int, error) {
	flavors, err := engine.service(meta).ListFlavors()
	if err != nil {
		return 0, fmt.Errorf("error getting %s flavors: %v", engine.label, err)
	}
	for _, flavor := range flavors {
		if flavor.ID == id {
			return int(flavor.RAM), nil
		}
	}
	return 0, fmt.Errorf("invalid %s flavor id [%s]", engine.label, id)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ổ đĩa đã được autoscaling tăng lên lớn hơn giá trị trong .tf => không coi là thay đổi
func suppressManagedDatabaseAutoscaledSize(enableKey string) schema.SchemaDiffSuppressFunc {
	return func(k, old, new string, d *schema.ResourceData) bool {
		oldSize, err1 := strconv.Atoi(old)
		newSize, err2 := strconv.Atoi(new)
		return err1 == nil && err2 == nil && d.Id() != "" && oldSize > newSize && d.Get(enableKey).(bool)
	}
}

// ---------------------------------------------------------------------
// Instance Configuration
// ---------------------------------------------------------------------

type managedDatabaseFields map[string]gocmcapiv2.ManagedDatabaseConfigField

func indexManagedDatabaseFields(items []gocmcapiv2.ManagedDatabaseConfigField) managedDatabaseFields {
	fields := managedDatabaseFields{}
	for _, item := range items {
		fields[item.Name] = item
	}
	return fields
}

// checkManagedDatabaseConfigNames báo lỗi config sớm, thay vì sau khi đã tạo xong instance
func checkManagedDatabaseConfigNames(engine managedDatabaseEngine, meta interface{}, configs map[string]interface{}) error {
	options, err := engine.service(meta).GetConfigOptions()
	if err != nil {
		return fmt.Errorf("error reading the list of supported configs: %v", err)
	}
	fields := indexManagedDatabaseFields(options)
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

// sameManagedDatabaseConfigValue so sánh giống portal: số theo giá trị, danh sách không phân biệt thứ tự, chuỗi không phân biệt hoa thường
func sameManagedDatabaseConfigValue(field gocmcapiv2.ManagedDatabaseConfigField, a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	switch {
	case field.Type == "set" || field.Format == "csv":
		return normalizeConfigList(a) == normalizeConfigList(b)
	case field.Type == "int" || field.Type == "integer" || field.Type == "number":
		x, ok1 := new(big.Rat).SetString(a)
		y, ok2 := new(big.Rat).SetString(b)
		if ok1 && ok2 {
			return x.Cmp(y) == 0
		}
	}
	return strings.EqualFold(a, b)
}

func normalizeConfigList(value string) string {
	items := []string{}
	for _, item := range strings.Split(value, ",") {
		if item = strings.ToLower(strings.TrimSpace(item)); item != "" {
			items = append(items, item)
		}
	}
	sort.Strings(items)
	return strings.Join(items, ",")
}

// getChangedManagedDatabaseConfigs trả về các config khác với giá trị đang chạy, báo lỗi nếu có config không sửa được trên instance đang chạy
func getChangedManagedDatabaseConfigs(desired map[string]interface{}, fields managedDatabaseFields) (map[string]interface{}, error) {
	changed := map[string]interface{}{}
	for name, value := range desired {
		field, ok := fields[name]
		if !ok {
			return nil, fmt.Errorf("config `%s` is not supported", name)
		}
		if sameManagedDatabaseConfigValue(field, string(field.Current), value.(string)) {
			continue
		}
		if field.IsBootstrap() {
			return nil, fmt.Errorf("config `%s` can only be set when the instance is created, please set it in a configuration template", name)
		}
		changed[name] = value
	}
	return changed, nil
}

func getManagedDatabaseRestartConfigs(changed map[string]interface{}, fields managedDatabaseFields) []string {
	names := []string{}
	for name := range changed {
		if fields[name].ApplyMode == "rolling_restart" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// ---------------------------------------------------------------------
// Id của các resource con: <instance_id>/<kind>/<name>
// ---------------------------------------------------------------------

func buildManagedDatabaseChildID(instanceId, kind, name string) string {
	return instanceId + "/" + kind + "/" + name
}

func parseManagedDatabaseChildID(id, kind string) (string, string, error) {
	parts := strings.Split(id, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] != kind || parts[2] == "" {
		return "", "", fmt.Errorf("invalid id `%s`, expected format: <instance_id>/%s/<name>", id, kind)
	}
	return parts[0], parts[2], nil
}
