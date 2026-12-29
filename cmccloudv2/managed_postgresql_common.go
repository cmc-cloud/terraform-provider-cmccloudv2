package cmccloudv2

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
)

// ---------------------------------------------------------------------
// Instance Configuration
// ---------------------------------------------------------------------

// các config có trường riêng trong schema, không cho khai báo trong `configs`
var managedPostgresqlDedicatedConfigs = []string{
	"max_connections", "work_mem", "maintenance_work_mem",
	"statement_timeout", "lock_timeout", "idle_in_transaction_session_timeout", "log_min_duration_statement",
}

// getManagedPostgresqlInstance đọc instance, các tham số được lấy theo giá trị đang chạy vì giá trị trong api instance
// có thể đã cũ nếu khách sửa ở trang Configuration của portal
func getManagedPostgresqlInstance(client *gocmcapiv2.Client, id string) (gocmcapiv2.ManagedPostgresqlInstance, managedDatabaseFields, error) {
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
	fields := indexManagedDatabaseFields(config.Fields)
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
