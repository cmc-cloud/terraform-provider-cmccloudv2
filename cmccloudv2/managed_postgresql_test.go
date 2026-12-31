package cmccloudv2

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/terraform"
)

const pgInstance = "cmccloudv2_managed_postgresql_instance.main"

func TestProviderSchema(t *testing.T) {
	for name, r := range Provider().(*schema.Provider).ResourcesMap {
		if strings.HasPrefix(name, "cmccloudv2_managed_postgresql_") {
			if err := r.InternalValidate(nil, true); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func pgInstanceConfig(label, name, flavor, extra string) string {
	return fmt.Sprintf(`
resource "cmccloudv2_managed_postgresql_instance" "%s" {
  name         = "%s"
  billing_mode = "monthly"
  version      = "17.12"
  flavor_id    = "%s"
  lb_subnet_id = "%s"
  %s
}
`, label, name, flavor, fakeSubnetId, extra)
}

func pgMain(extra string) string {
	return pgInstanceConfig("main", "pg-main", fakeSmallFlavor, "admin_password = \"Abcdef123456!\"\n"+extra)
}

func expectErr(config, pattern string) resource.TestStep {
	return resource.TestStep{Config: config, ExpectError: regexp.MustCompile(`(?s)` + pattern)}
}

func attr(name, value string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttr(pgInstance, name, value)
}

func (f *fakePostgresqlAPI) expectCalls(call string, count int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if got := f.countCalls(call); got != count {
			return fmt.Errorf("expected %d calls of %q, got %d: %v", count, call, got, f.calls)
		}
		return nil
	}
}

func TestManagedPostgresqlInstanceLifecycle(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	f.test(t,
		expectErr(pgInstanceConfig("main", "pg-main", fakeSmallFlavor, "volume_size = 20"), "admin_password. is required"),
		expectErr(pgMain("volume_size = 25"), "multiple of 10"),
		expectErr(strings.Replace(pgMain("volume_size = 20"), "17.12", "17.1", 1), "version `17.1` is not supported.*16.16, 17.12"),
		expectErr(pgMain("volume_size = 100\nstorage_autoscaling_max = 50"), "must not be greater than"),
		resource.TestStep{
			Config: pgMain("volume_size = 20\ntags {\n key = \"env\"\n value = \"dev\"\n}"),
			Check: resource.ComposeTestCheckFunc(
				attr("status", "active"), attr("max_connections", "100"), attr("work_mem", "32"), attr("maintenance_work_mem", "64"),
				attr("readwrite_domain", "pg-main-rw.internal"), attr("enable_pitr", "true"), attr("enable_lb_internal", "true"),
				f.expectCalls("/update_settings", 0),
			),
		},
		resource.TestStep{
			Config: pgMain("volume_size = 20"), ResourceName: pgInstance, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"admin_password"},
		},
		expectErr(pgMain("volume_size = 20\nmax_connections = 200"), "allow_config_restart"),
		expectErr(pgInstanceConfig("main", "pg-main", fakeSmallFlavor, "volume_size = 20\nadmin_password = \"Another123456!\""), "can not be changed"),
		resource.TestStep{
			Config: pgInstanceConfig("main", "pg-main", fakeLargeFlavor, `admin_password = "Abcdef123456!"
				volume_size = 40
				max_connections = 200
				allow_config_restart = true
				work_mem = 16
				retention_max_age = 30
				storage_autoscaling_threshold = 80`),
			Check: resource.ComposeTestCheckFunc(
				attr("flavor_id", fakeLargeFlavor), attr("volume_size", "40"), attr("max_connections", "200"), attr("work_mem", "16"),
				attr("retention_max_age", "30"), attr("storage_autoscaling_threshold", "80"), attr("tags.#", "0"),
				f.expectCalls("POST postgresql/cluster", 1), // không tạo lại instance
			),
		},
	)
	if len(f.instances) != 0 {
		t.Errorf("instance was not deleted")
	}
}

func TestManagedPostgresqlInstanceJobFailed(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	f.failJob = "backup_policy"
	f.test(t,
		resource.TestStep{Config: pgMain("volume_size = 20")},
		expectErr(pgMain("volume_size = 20\nretention_max_age = 30"), "job failed on purpose"),
	)
}

func TestManagedPostgresqlInstanceAutoscaledVolume(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	grow := func() {
		f.Lock()
		defer f.Unlock()
		f.only()["volume_size"] = 60
	}
	f.test(t,
		resource.TestStep{Config: pgMain("volume_size = 20")},
		resource.TestStep{PreConfig: grow, Config: pgMain("volume_size = 20"), Check: attr("volume_size", "60")},
		resource.TestStep{
			Config: pgMain("volume_size = 20\nwal_storage_size = 30"),
			Check: resource.ComposeTestCheckFunc(attr("wal_storage_size", "30"), func(*terraform.State) error {
				if size := f.body("POST resize_volume")["volume_size"]; size != float64(60) {
					return fmt.Errorf("volume_size = %v, expected the current size", size)
				}
				return nil
			}),
		},
		expectErr(pgMain("volume_size = 20\nwal_storage_size = 30\nenable_storage_autoscaling = false"), "can not be decreased, the current size is 60 GB"),
	)
}

func TestManagedPostgresqlInstanceConfigs(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	running := func(name, value string) resource.TestCheckFunc {
		return func(*terraform.State) error {
			f.Lock()
			defer f.Unlock()
			if got := f.configs[f.only()["id"].(string)][name]; got != value {
				return fmt.Errorf("%s = %s, expected %s", name, got, value)
			}
			return nil
		}
	}
	portalEdit := func() {
		f.Lock()
		defer f.Unlock()
		f.configs[f.only()["id"].(string)]["random_page_cost"] = "3"
	}
	f.test(t,
		expectErr(pgMain("volume_size = 20\nconfigs = { max_connections = \"200\" }"), "must be set by the argument"),
		expectErr(pgMain("volume_size = 20\nconfigs = { unknown = \"1\" }"), "is not supported"),
		expectErr(pgMain("volume_size = 20\nconfigs = { wal_segment_size = \"32\" }"), "configuration template"),
		// config cần restart được áp ngay khi tạo mới mà không cần xác nhận
		resource.TestStep{
			Config: pgMain("volume_size = 20\nconfigs = {\n random_page_cost = \"2.0\"\n client_min_messages = \"NOTICE\"\n shared_buffers = \"2000\"\n}"),
			Check:  resource.ComposeTestCheckFunc(running("random_page_cost", "2.0"), running("shared_buffers", "2000"), running("client_min_messages", "notice")),
		},
		expectErr(pgMain("volume_size = 20\nconfigs = {\n random_page_cost = \"2.0\"\n shared_buffers = \"3000\"\n}"), "allow_config_restart"),
		// bỏ key => giữ nguyên giá trị trên instance
		resource.TestStep{
			Config: pgMain("volume_size = 20\nconfigs = {\n random_page_cost = \"2\"\n}"),
			Check:  resource.ComposeTestCheckFunc(running("shared_buffers", "2000"), attr("configs.%", "1")),
		},
		// sửa ở portal => terraform đưa về giá trị trong .tf
		resource.TestStep{
			PreConfig: portalEdit,
			Config:    pgMain("volume_size = 20\nconfigs = {\n random_page_cost = \"2\"\n}"),
			Check:     running("random_page_cost", "2"),
		},
	)
}

func TestManagedPostgresqlInstanceTemplate(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	template := func(value string) string {
		return `
resource "cmccloudv2_managed_postgresql_config_template" "t" {
  name    = "tpl"
  configs = { max_connections = "` + value + `", wal_segment_size = "32" }
}
data "cmccloudv2_managed_postgresql_config_template" "t" {
  name = cmccloudv2_managed_postgresql_config_template.t.name
}
`
	}
	extra := "volume_size = 20\nconfig_template_id = cmccloudv2_managed_postgresql_config_template.t.id\n"
	f.test(t,
		resource.TestStep{
			Config: template("300") + pgMain(extra),
			Check: resource.ComposeTestCheckFunc(attr("max_connections", "300"),
				resource.TestCheckResourceAttr("data.cmccloudv2_managed_postgresql_config_template.t", "configs.max_connections", "300")),
		},
		// sửa template không ảnh hưởng instance
		resource.TestStep{
			Config: template("400") + pgMain(extra),
			Check: resource.ComposeTestCheckFunc(attr("max_connections", "300"), f.expectCalls("POST postgresql/cluster", 1),
				resource.TestCheckResourceAttr("cmccloudv2_managed_postgresql_config_template.t", "configs.max_connections", "400")),
		},
	)
}

func settingAttrs(name, statement, lock, idle, logMin string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(name, "statement_timeout", statement), resource.TestCheckResourceAttr(name, "lock_timeout", lock),
		resource.TestCheckResourceAttr(name, "idle_in_transaction_session_timeout", idle), resource.TestCheckResourceAttr(name, "log_min_duration_statement", logMin),
	)
}

const pgSettingTemplate = `
resource "cmccloudv2_managed_postgresql_config_template" "t" {
  name    = "tpl"
  configs = { statement_timeout = "30000", lock_timeout = "5000", log_min_duration_statement = "1000", work_mem = "8192" }
}
`

const pgSettingExtra = "volume_size = 20\nconfig_template_id = cmccloudv2_managed_postgresql_config_template.t.id\n"

// trường không khai báo thì giữ giá trị của template
func TestManagedPostgresqlInstanceTemplateSettings(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	f.test(t,
		resource.TestStep{
			Config: pgSettingTemplate + pgMain(pgSettingExtra),
			Check: resource.ComposeTestCheckFunc(settingAttrs(pgInstance, "30000", "5000", "0", "1000"), attr("work_mem", "8"),
				f.expectCalls("/update_settings", 0)),
		},
		// đổi 1 trường không làm mất giá trị của các trường khác
		resource.TestStep{
			Config: pgSettingTemplate + pgMain(pgSettingExtra+"statement_timeout = 0"),
			Check:  resource.ComposeTestCheckFunc(settingAttrs(pgInstance, "0", "5000", "0", "1000"), attr("work_mem", "8")),
		},
	)
}

// trường có khai báo (kể cả giá trị 0 hoặc bằng giá trị mặc định) thì ghi đè template
func TestManagedPostgresqlInstanceTemplateOverride(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	f.test(t, resource.TestStep{
		Config: pgSettingTemplate + pgMain(pgSettingExtra+"statement_timeout = 60000\nlock_timeout = 0"),
		Check: resource.ComposeTestCheckFunc(settingAttrs(pgInstance, "60000", "0", "0", "1000"), attr("work_mem", "8"),
			f.expectCalls("/update_settings", 1)),
	})
}

// không dùng template: giá trị mặc định của provider, instance restore giữ giá trị của instance nguồn
func TestManagedPostgresqlInstanceDefaultSettings(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	source := pgMain("volume_size = 20\nlock_timeout = 3000")
	f.test(t,
		resource.TestStep{Config: pgMain("volume_size = 20"), Check: settingAttrs(pgInstance, "60000", "0", "0", "20000")},
		resource.TestStep{
			Config: source + pgInstanceConfig("copy", "pg-copy", fakeSmallFlavor, `volume_size = 20
  statement_timeout = 0
  restore {
    source_instance_id = cmccloudv2_managed_postgresql_instance.main.id
    pitr_time          = "2026-07-01 20:00:00+07:00"
  }`),
			Check: settingAttrs("cmccloudv2_managed_postgresql_instance.copy", "0", "3000", "0", "20000"),
		},
	)
}

func TestManagedPostgresqlInstanceRestore(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	source := pgMain("volume_size = 40\nenable_audit = true\nbackup_creation_cron = \"0 3 * * *\"")
	restored := func(flavor, extra string) string {
		return source + pgInstanceConfig("copy", "pg-copy", flavor, extra+`
  restore {
    source_instance_id = cmccloudv2_managed_postgresql_instance.main.id
    pitr_time         = "2026-07-01 20:00:00+07:00"
  }`)
	}
	const copyName = "cmccloudv2_managed_postgresql_instance.copy"
	f.test(t,
		resource.TestStep{Config: source},
		resource.TestStep{
			Config: restored(fakeLargeFlavor, "volume_size = 60\nenable_audit = true\ntags {\n key = \"a\"\n value = \"b\"\n}"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(copyName, "flavor_id", fakeLargeFlavor),
				resource.TestCheckResourceAttr(copyName, "volume_size", "60"),
				resource.TestCheckResourceAttr(copyName, "backup_creation_cron", "0 2 * * *"),
				resource.TestCheckResourceAttr(copyName, "tags.#", "1"),
				f.expectCalls("/backup/restore", 1),
			),
		},
		// khối restore bỏ được mà không tạo lại instance
		resource.TestStep{
			Config: source + pgInstanceConfig("copy", "pg-copy", fakeLargeFlavor, "volume_size = 60\nenable_audit = true\ntags {\n key = \"a\"\n value = \"b\"\n}"),
			Check:  resource.ComposeTestCheckFunc(f.expectCalls("/backup/restore", 1), f.expectCalls("POST postgresql/cluster", 1)),
		},
	)
}

func TestManagedPostgresqlChildren(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	config := func(owner, privilege, limit string) string {
		return pgMain("volume_size = 20") + fmt.Sprintf(`
data "cmccloudv2_managed_postgresql_flavor" "large" {
  ram = 16
}
resource "cmccloudv2_managed_postgresql_role" "app" {
  instance_id       = cmccloudv2_managed_postgresql_instance.main.id
  name             = "app"
  password         = "Abcdef123"
  connection_limit = %s
  member_of        = ["pg_monitor"]
}
resource "cmccloudv2_managed_postgresql_role" "report" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  name       = "report"
}
resource "cmccloudv2_managed_postgresql_database" "message_codes" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  name       = "message_codes"
  owner      = cmccloudv2_managed_postgresql_role.%s.name
}
resource "cmccloudv2_managed_postgresql_database" "other" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  name       = "other"
}
resource "cmccloudv2_managed_postgresql_role_privilege" "report" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  role       = cmccloudv2_managed_postgresql_role.report.name
  database   = cmccloudv2_managed_postgresql_database.other.name
  privilege  = "%s"
}
resource "cmccloudv2_managed_postgresql_backup" "b1" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  name       = "b1"
}
`, limit, owner, privilege)
	}
	check := resource.TestCheckResourceAttr
	f.test(t,
		resource.TestStep{
			Config: config("app", "readonly", "10"),
			Check: resource.ComposeTestCheckFunc(
				check("data.cmccloudv2_managed_postgresql_flavor.large", "id", fakeLargeFlavor),
				check("cmccloudv2_managed_postgresql_role.app", "connection_limit", "10"),
				check("cmccloudv2_managed_postgresql_role.app", "member_of.#", "1"),
				check("cmccloudv2_managed_postgresql_database.message_codes", "owner", "app"),
				check("cmccloudv2_managed_postgresql_database.other", "owner", "admin"),
				check("cmccloudv2_managed_postgresql_backup.b1", "status", "completed"),
			),
		},
		resource.TestStep{
			Config: config("report", "readwrite", "20"),
			Check: resource.ComposeTestCheckFunc(
				check("cmccloudv2_managed_postgresql_database.message_codes", "owner", "report"),
				check("cmccloudv2_managed_postgresql_role_privilege.report", "privilege", "readwrite"),
				check("cmccloudv2_managed_postgresql_role.app", "connection_limit", "20"),
				f.expectCalls("/database", 2), // đổi owner không tạo lại database
			),
		},
		resource.TestStep{Config: config("report", "readwrite", "20"), ResourceName: "cmccloudv2_managed_postgresql_role.app", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"password"}},
		resource.TestStep{Config: config("report", "readwrite", "20"), ResourceName: "cmccloudv2_managed_postgresql_role_privilege.report", ImportState: true, ImportStateVerify: true},
		resource.TestStep{Config: config("report", "readwrite", "20"), ResourceName: "cmccloudv2_managed_postgresql_backup.b1", ImportState: true, ImportStateVerify: true},
	)
	if f.privs["report/other"] != "none" {
		t.Errorf("privilege was not removed: %v", f.privs)
	}
}

// tách riêng vì test framework làm mất state khi có lỗi ở bước refresh
func TestManagedPostgresqlInstanceRestoreInvalid(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	source := pgMain("volume_size = 40\nenable_audit = true")
	restored := func(restore string) string {
		return source + pgInstanceConfig("copy", "pg-copy", fakeSmallFlavor, "volume_size = 40\nrestore {\n"+restore+"\n}")
	}
	f.test(t,
		expectErr(restored(`source_instance_id = "`+fakeSubnetId+`"`), "exactly one of"),
		resource.TestStep{Config: source},
		expectErr(restored("source_instance_id = cmccloudv2_managed_postgresql_instance.main.id\nbackup_name = \"b1\""), "`enable_audit` must be `true`"),
	)
	if count := f.countCalls("/backup/restore"); count != 0 {
		t.Errorf("restore was called %d times", count)
	}
}

func TestPostgresqlValueParsers(t *testing.T) {
	for _, c := range []struct {
		value, unit string
		want        int
		ok          bool
	}{{"32768", "kB", 32, true}, {"16384", "8kB", 128, true}, {"64MB", "", 64, true}, {"1GB", "kB", 1024, true}, {"32", "", 0, false}, {"x", "kB", 0, false}} {
		if got, ok := parsePostgresqlMB(c.value, c.unit); got != c.want || ok != c.ok {
			t.Errorf("parsePostgresqlMB(%q, %q) = %d, %v", c.value, c.unit, got, ok)
		}
	}
	for value, want := range map[string]int{"60000": 60000, "60s": 60000, "1min": 60000, "-1": -1, "0": 0} {
		if got, ok := parsePostgresqlMs(value, "ms"); got != want || !ok {
			t.Errorf("parsePostgresqlMs(%q) = %d, %v", value, got, ok)
		}
	}
}

func TestSameManagedPostgresqlConfigValue(t *testing.T) {
	for _, c := range []struct {
		field gocmcapiv2.ManagedDatabaseConfigField
		a, b  string
		same  bool
	}{
		{gocmcapiv2.ManagedDatabaseConfigField{Type: "number"}, "1.0", "1", true},
		{gocmcapiv2.ManagedDatabaseConfigField{Type: "int"}, "18446744073709551615", "18446744073709551614", false},
		{gocmcapiv2.ManagedDatabaseConfigField{Type: "enum"}, "ON", "on", true},
		{gocmcapiv2.ManagedDatabaseConfigField{Type: "string", Format: "csv"}, "a, b", "B,a", true},
		{gocmcapiv2.ManagedDatabaseConfigField{Type: "string"}, "a,b", "b,a", false},
	} {
		if got := sameManagedDatabaseConfigValue(c.field, c.a, c.b); got != c.same {
			t.Errorf("same(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
