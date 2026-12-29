package cmccloudv2

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

// thời gian chờ giữa các lần kiểm tra trạng thái instance
var (
	managedPostgresqlWaitDelay = 10 * time.Second
	managedPostgresqlWaitPoll  = 20 * time.Second
)

// backend từ chối mọi thay đổi khi instance đang có job chạy, trong khi terraform xử lý song song
// nhiều resource của cùng 1 instance => mỗi instance chỉ cho chạy 1 thao tác tại 1 thời điểm
var managedPostgresqlLocks sync.Map

func lockManagedPostgresqlInstance(id string) func() {
	value, _ := managedPostgresqlLocks.LoadOrStore(id, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

// withManagedPostgresqlInstance giữ khóa của instance, chờ các job đang chạy xong rồi mới gọi action
func withManagedPostgresqlInstance(d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration, action func() error) error {
	defer lockManagedPostgresqlInstance(instanceId)()
	if err := waitUntilManagedPostgresqlInstanceIdle(d, meta, instanceId, timeout); err != nil {
		return err
	}
	return action()
}

// waitUntilManagedPostgresqlInstanceIdle chờ instance không còn job nào, không quan tâm job đó thành công hay không
func waitUntilManagedPostgresqlInstanceIdle(d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration) error {
	instance, err := getClient(meta).ManagedPostgresql.Get(instanceId)
	if err != nil {
		return err
	}
	if managedPostgresqlJobState(instance) == "done" {
		return nil
	}
	_, err = waitManagedPostgresqlInstance(d, meta, instanceId, timeout, nil)
	return err
}

// waitUntilManagedPostgresqlJobFinished chờ job vừa gửi hoàn thành, trả về lỗi nếu job đó thất bại
func waitUntilManagedPostgresqlJobFinished(d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration) error {
	instance, err := waitManagedPostgresqlInstance(d, meta, instanceId, timeout, []string{"error"})
	if err != nil {
		return err
	}
	if instance.TaskError != "" {
		return errors.New(instance.TaskError)
	}
	return nil
}

func waitManagedPostgresqlInstance(d *schema.ResourceData, meta interface{}, instanceId string, timeout time.Duration, errorStatus []string) (gocmcapiv2.ManagedPostgresqlInstance, error) {
	var last gocmcapiv2.ManagedPostgresqlInstance
	_, err := waitUntilResourceIdStatusChanged(instanceId, d, meta, []string{"done", "error"}, errorStatus, WaitConf{
		Timeout:    timeout,
		Delay:      managedPostgresqlWaitDelay,
		MinTimeout: managedPostgresqlWaitPoll,
	}, func(id string) (any, error) {
		instance, err := getClient(meta).ManagedPostgresql.Get(id)
		if err == nil {
			last = instance
		}
		return instance, err
	}, func(obj interface{}) string {
		return managedPostgresqlJobState(obj.(gocmcapiv2.ManagedPostgresqlInstance))
	})
	if err != nil && last.TaskError != "" {
		err = fmt.Errorf("%v: %s", err, last.TaskError)
	}
	return last, err
}

func managedPostgresqlJobState(instance gocmcapiv2.ManagedPostgresqlInstance) string {
	switch {
	case instance.TaskState != "" || strings.EqualFold(instance.Status, "creating"):
		return "processing"
	case strings.EqualFold(instance.Status, "error"):
		return "error"
	default:
		return "done"
	}
}

// ---------------------------------------------------------------------
// Instance Configuration
// ---------------------------------------------------------------------

// các config có trường riêng trong schema, không cho khai báo trong `configs`
var managedPostgresqlDedicatedConfigs = []string{
	"max_connections", "work_mem", "maintenance_work_mem",
	"statement_timeout", "lock_timeout", "idle_in_transaction_session_timeout", "log_min_duration_statement",
}

type managedPostgresqlFields map[string]gocmcapiv2.ManagedPostgresqlConfigField

func indexManagedPostgresqlFields(items []gocmcapiv2.ManagedPostgresqlConfigField) managedPostgresqlFields {
	fields := managedPostgresqlFields{}
	for _, item := range items {
		fields[item.Name] = item
	}
	return fields
}

// getManagedPostgresqlInstance đọc instance, các tham số được lấy theo giá trị đang chạy vì giá trị trong api instance
// có thể đã cũ nếu khách sửa ở trang Configuration của portal
func getManagedPostgresqlInstance(client *gocmcapiv2.Client, id string) (gocmcapiv2.ManagedPostgresqlInstance, managedPostgresqlFields, error) {
	if err := client.ManagedPostgresql.Sync(id); err != nil {
		// vẫn dùng được dữ liệu của lần đồng bộ trước
		gocmcapiv2.Logo("[WARN] can not sync postgresql instance "+id+": ", err.Error())
	}
	instance, err := client.ManagedPostgresql.Get(id)
	if err != nil {
		return instance, nil, err
	}
	if !bool(instance.SupportConfiguration) || !strings.EqualFold(instance.Status, "active") {
		return instance, nil, nil
	}
	config, err := client.ManagedPostgresql.GetConfig(id)
	if err != nil {
		return instance, nil, fmt.Errorf("error reading configuration of instance %s: %w", id, err)
	}
	fields := indexManagedPostgresqlFields(config.Fields)
	overrides := []struct {
		name   string
		target *gocmcapiv2.FlexInt
		parse  func(value, unit string) (int, bool)
	}{
		{"max_connections", &instance.MaxConnections, parsePostgresqlInt},
		{"work_mem", &instance.WorkMem, parsePostgresqlMB},
		{"maintenance_work_mem", &instance.MaintenanceWorkMem, parsePostgresqlMB},
		{"statement_timeout", &instance.StatementTimeout, parsePostgresqlMs},
		{"lock_timeout", &instance.LockTimeout, parsePostgresqlMs},
		{"idle_in_transaction_session_timeout", &instance.IdleInTransactionSessionTimeout, parsePostgresqlMs},
		{"log_min_duration_statement", &instance.LogMinDurationStatement, parsePostgresqlMs},
	}
	for _, item := range overrides {
		if field, ok := fields[item.name]; ok {
			if n, ok := item.parse(string(field.Current), field.Unit); ok {
				*item.target = gocmcapiv2.FlexInt(n)
			}
		}
	}
	return instance, fields, nil
}

var postgresqlSizeRegex = regexp.MustCompile(`^(-?\d+)\s*([0-9]*[a-zA-Z]*)$`)

// tách "32MB" thành số và đơn vị, không có đơn vị trong giá trị thì dùng đơn vị của config
func splitPostgresqlValue(value, unit string) (int, string, bool) {
	m := postgresqlSizeRegex.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return 0, "", false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, "", false
	}
	if m[2] != "" {
		unit = m[2]
	}
	return n, strings.ToLower(unit), true
}

func parsePostgresqlInt(value, _ string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	return n, err == nil
}

func parsePostgresqlMB(value, unit string) (int, bool) {
	n, unit, ok := splitPostgresqlValue(value, unit)
	multipliers := map[string]int{"b": 1, "kb": 1 << 10, "8kb": 8 << 10, "mb": 1 << 20, "gb": 1 << 30}
	multiplier, known := multipliers[unit]
	if !ok || !known {
		return 0, false
	}
	return n * multiplier / (1 << 20), true
}

func parsePostgresqlMs(value, unit string) (int, bool) {
	n, unit, ok := splitPostgresqlValue(value, unit)
	multipliers := map[string]int{"": 1, "ms": 1, "s": 1000, "min": 60000, "h": 3600000}
	multiplier, known := multipliers[unit]
	if !ok || !known {
		return 0, false
	}
	if n < 0 {
		return n, true // -1 = tắt
	}
	return n * multiplier, true
}

// sameManagedPostgresqlConfigValue so sánh giống portal: số theo giá trị, danh sách không phân biệt thứ tự, chuỗi không phân biệt hoa thường
func sameManagedPostgresqlConfigValue(field gocmcapiv2.ManagedPostgresqlConfigField, a, b string) bool {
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

// getChangedManagedPostgresqlConfigs trả về các config khác với giá trị đang chạy, báo lỗi nếu có config không sửa được trên instance đang chạy
func getChangedManagedPostgresqlConfigs(desired map[string]interface{}, fields managedPostgresqlFields) (map[string]interface{}, error) {
	changed := map[string]interface{}{}
	for name, value := range desired {
		field, ok := fields[name]
		if !ok {
			return nil, fmt.Errorf("config `%s` is not supported", name)
		}
		if sameManagedPostgresqlConfigValue(field, string(field.Current), value.(string)) {
			continue
		}
		if field.IsBootstrap() {
			return nil, fmt.Errorf("config `%s` can only be set when the instance is created, please set it in a configuration template", name)
		}
		changed[name] = value
	}
	return changed, nil
}

func getManagedPostgresqlRestartConfigs(changed map[string]interface{}, fields managedPostgresqlFields) []string {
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

func buildManagedPostgresqlChildID(instanceId, kind, name string) string {
	return instanceId + "/" + kind + "/" + name
}

func parseManagedPostgresqlChildID(id, kind string) (string, string, error) {
	parts := strings.Split(id, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] != kind || parts[2] == "" {
		return "", "", fmt.Errorf("invalid id `%s`, expected format: <instance_id>/%s/<name>", id, kind)
	}
	return parts[0], parts[2], nil
}
