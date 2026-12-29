package cmccloudv2

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/terraform"
)

const mysqlInstance = "cmccloudv2_managed_mysql_instance.main"

func (f *fakePostgresqlAPI) newMysqlInstance(values fakeObject) string {
	id := f.uuid()
	values["id"], values["status"], values["created"] = id, "creating", "2026-01-01 00:00:00"
	values["support_configuration"], values["lb_vip"] = true, "10.0.0.5"
	for _, key := range []string{"lb_source_cidrs", "lb_dashboard_source_cidrs"} {
		values[key] = []string{}
	}
	f.instances[id] = values
	f.configs[id] = map[string]string{"max_connections": "100", "random_page_cost": "4", "wal_segment_size": "16"}
	f.databases[id] = map[string]string{}
	f.jobs[id] = 2
	return id
}

// handleMysql giả lập api /mysql
func (f *fakePostgresqlAPI) handleMysql(method string, p []string, body fakeObject) (int, interface{}) {
	ok := fakeObject{"success": true}
	switch {
	case p[0] == "flavor":
		return 200, []fakeObject{{"id": fakeSmallFlavor, "name": "small", "vcpus": 2, "ram": 4}, {"id": fakeLargeFlavor, "name": "large", "vcpus": 4, "ram": 16}}
	case p[0] == "version":
		return 200, []fakeObject{{"id": "8.0.46-38.1", "name": "8.0.46-38.1"}}
	case len(p) == 1 && method == "GET":
		return 200, []fakeObject{}
	case len(p) == 1:
		if body["proxy_domain"] == "" {
			body["proxy_domain"] = body["name"].(string) + ".internal"
		}
		body["ram"] = f.flavorRAM(body["flavor_id"])
		return 200, fakeObject{"id": f.newMysqlInstance(body)}
	}
	id := p[1]
	c, found := f.instances[id]
	if !found {
		return 400, "Instance not found"
	}
	if len(p) == 2 {
		if method == "DELETE" {
			f.jobs[id], c["deleting"] = 1, true
			return 200, ok
		}
		return f.getInstance(id, c)
	}
	if method != "GET" && f.jobs[id] > 0 {
		return 400, "You can not perform this action on this `MYSQL` until the action finished"
	}
	switch p[2] {
	case "database":
		if method == "GET" {
			items := []fakeObject{}
			for name, state := range f.databases[id] {
				if state == "creating" { // chỉ có trong danh sách từ lần đọc thứ 2
					f.databases[id][name] = "created"
					continue
				}
				items = append(items, fakeObject{"name": name})
			}
			return 200, items
		}
		if method == "DELETE" {
			delete(f.databases[id], p[3])
			return 200, ok
		}
		f.databases[id][body["name"].(string)] = "creating"
		return 200, fakeObject{"id": body["name"]}
	case "user":
		return f.handleMysqlUser(method, id, p[3:], body)
	case "backup":
		switch {
		case method == "GET":
			return 200, f.backups[id]
		case method == "DELETE":
			f.backups[id] = nil
			return 200, ok
		case len(p) == 4: // restore_to_new
			copied := fakeObject{}
			for key, value := range c {
				copied[key] = value
			}
			copied["name"], copied["tags"], copied["config_template_id"] = body["name"], nil, nil
			copied["proxy_domain"] = body["name"].(string) + "-x1y2.internal"
			return 200, fakeObject{"success": true, "id": f.newMysqlInstance(copied)}
		}
		f.backups[id] = append(f.backups[id], fakeObject{"name": body["name"], "status": "Succeeded", "created": "2026-01-02 00:00:00"})
		f.jobs[id] = 2
		return 200, fakeObject{"id": f.uuid()}
	}
	if size, sent := body["volume_size"]; sent && toFloat(size) < toFloat(c["volume_size"]) {
		return 400, "You can't decrease volume size"
	}
	for key, value := range body {
		c[key] = value
	}
	c["ram"] = f.flavorRAM(c["flavor_id"])
	f.jobs[id] = 2
	return 200, ok
}

func (f *fakePostgresqlAPI) handleMysqlUser(method, id string, p []string, body fakeObject) (int, interface{}) {
	if f.failJob == "user_disabled" {
		return 404, "Not found"
	}
	if method == "POST" {
		f.users[id+"/"+body["name"].(string)+"/"+body["host"].(string)] = body
		return 200, fakeObject{"success": true}
	}
	key := id + "/" + strings.Join(p, "/")
	user, found := f.users[key]
	if !found {
		return 400, "Invalid user name"
	}
	switch method {
	case "PUT":
		if f.failJob == "user_update" {
			return 400, "update failed on purpose"
		}
		user["global_privileges"], user["database_privileges"] = body["global_privileges"], body["database_privileges"]
		if body["password"] != nil {
			user["password"] = body["password"]
		}
	case "DELETE":
		delete(f.users, key)
	default:
		return 200, fakeObject{"name": user["name"], "host": user["host"], "global_privileges": user["global_privileges"], "database_privileges": user["database_privileges"]}
	}
	return 200, fakeObject{"success": true}
}

func mysqlConfig(label, name, flavor, extra string) string {
	return fmt.Sprintf(`
resource "cmccloudv2_managed_mysql_instance" "%s" {
  name         = "%s"
  billing_mode = "monthly"
  version      = "8.0.46-38.1"
  flavor_id    = "%s"
  volume_type  = "ssd"
  lb_subnet_id = "%s"
  %s
}
`, label, name, flavor, fakeSubnetId, extra)
}

func mysqlMain(extra string) string { return mysqlConfig("main", "my-main", fakeSmallFlavor, extra) }

func mysqlAttr(name, value string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttr(mysqlInstance, name, value)
}

func TestManagedMysqlSchema(t *testing.T) {
	p := Provider().(*schema.Provider)
	names := []string{}
	for name, r := range p.ResourcesMap {
		if strings.HasPrefix(name, "cmccloudv2_managed_mysql_") {
			names = append(names, strings.TrimPrefix(name, "cmccloudv2_managed_mysql_"))
			if err := r.InternalValidate(nil, true); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	sort.Strings(names)
	if got := strings.Join(names, ","); got != "backup,config_template,database,instance,user" {
		t.Errorf("unexpected resources: %s", got)
	}
}

func TestManagedMysqlInstanceLifecycle(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	f.test(t,
		expectErr(strings.Replace(mysqlMain("volume_size = 20"), "8.0.46-38.1", "5.7", 1), "version `5.7` is not supported"),
		expectErr(mysqlMain("volume_size = 20\nmode = \"cluster\""), "`cluster_size` is required"),
		expectErr(mysqlMain("volume_size = 20\ncluster_size = 3"), "can only be set when"),
		expectErr(mysqlMain("volume_size = 20\nenable_backup = false\nenable_pitr = true"), "requires `enable_backup`"),
		resource.TestStep{
			Config: mysqlMain("volume_size = 20\nmode = \"cluster\"\ncluster_size = 3\nenable_mtls = true\nlb_source_cidrs = [\"10.0.0.0/8\"]\ntags {\n key = \"env\"\n value = \"dev\"\n}"),
			Check: resource.ComposeTestCheckFunc(
				mysqlAttr("status", "active"), mysqlAttr("proxy_domain", "my-main.internal"), mysqlAttr("proxy_ip", "10.0.0.5"),
				mysqlAttr("cluster_size", "3"), mysqlAttr("enable_mtls", "true"), mysqlAttr("lb_source_cidrs.#", "1"),
				mysqlAttr("retention_max_age", "14"), f.expectCalls("/resize", 0), f.expectCalls("/update_access_cidrs", 1),
			),
		},
		resource.TestStep{
			Config: mysqlMain("volume_size = 20\nmode = \"cluster\"\ncluster_size = 3"), ResourceName: mysqlInstance, ImportState: true, ImportStateVerify: true,
		},
		expectErr(mysqlMain("volume_size = 20\nmode = \"cluster\"\ncluster_size = 3"), "`enable_mtls` can not be changed"),
		resource.TestStep{
			Config: mysqlConfig("main", "my-main", fakeLargeFlavor, "volume_size = 40\nmode = \"cluster\"\ncluster_size = 5\nenable_mtls = true\nenable_pitr = true\nstorage_autoscaling_threshold = 80"),
			Check: resource.ComposeTestCheckFunc(
				mysqlAttr("flavor_id", fakeLargeFlavor), mysqlAttr("volume_size", "40"), mysqlAttr("cluster_size", "5"), mysqlAttr("enable_pitr", "true"),
				mysqlAttr("storage_autoscaling_threshold", "80"), mysqlAttr("lb_source_cidrs.#", "0"), mysqlAttr("tags.#", "0"),
				f.expectCalls("/resize_volume", 1), f.expectCalls("/resize", 1), f.expectCalls("POST mysql/cluster", 1),
			),
		},
		expectErr(mysqlConfig("main", "my-main", fakeLargeFlavor, "volume_size = 40\nmode = \"cluster\"\ncluster_size = 3\nenable_mtls = true"), "`cluster_size` can not be decreased"),
	)
	if len(f.instances) != 0 {
		t.Errorf("instance was not deleted")
	}
}

func TestManagedMysqlInstanceVolume(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	grow := func() {
		f.Lock()
		defer f.Unlock()
		f.only()["volume_size"] = 60
	}
	f.test(t,
		resource.TestStep{Config: mysqlMain("volume_size = 20")},
		// ổ đĩa tự tăng không bị coi là thay đổi, resize flavor gửi dung lượng thật
		resource.TestStep{PreConfig: grow, Config: mysqlConfig("main", "my-main", fakeLargeFlavor, "volume_size = 20"), Check: resource.ComposeTestCheckFunc(
			mysqlAttr("volume_size", "60"), f.expectCalls("/resize", 1), f.expectCalls("/resize_volume", 0))},
		// lớn hơn mức hỗ trợ của api online
		resource.TestStep{Config: mysqlConfig("main", "my-main", fakeLargeFlavor, "volume_size = 3000"), Check: resource.ComposeTestCheckFunc(
			mysqlAttr("volume_size", "3000"), f.expectCalls("/resize", 2), f.expectCalls("/resize_volume", 0))},
		// giảm dung lượng: backend từ chối
		expectErr(mysqlConfig("main", "my-main", fakeLargeFlavor, "volume_size = 20\nenable_storage_autoscaling = false"), "can't decrease volume size"),
	)
}

func TestManagedMysqlInstanceUnknownMtls(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	forget := func() {
		f.Lock()
		defer f.Unlock()
		f.only()["enable_mtls"] = nil
	}
	f.test(t,
		resource.TestStep{Config: mysqlMain("volume_size = 20")},
		// hệ thống không biết giá trị thật => chỉ ghi nhận
		resource.TestStep{PreConfig: forget, Config: mysqlMain("volume_size = 20\nenable_mtls = true"),
			Check: resource.ComposeTestCheckFunc(mysqlAttr("enable_mtls", "true"), f.expectCalls("POST mysql/cluster", 1))},
	)
}

func TestManagedMysqlInstanceConfigs(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	template := `
resource "cmccloudv2_managed_mysql_config_template" "t" {
  name    = "tpl"
  configs = { max_connections = "300" }
}
data "cmccloudv2_managed_mysql_config_template" "t" {
  name = cmccloudv2_managed_mysql_config_template.t.name
}
`
	extra := "volume_size = 20\nconfig_template_id = data.cmccloudv2_managed_mysql_config_template.t.id\n"
	f.test(t,
		expectErr(mysqlMain("volume_size = 20\nconfigs = { unknown = \"1\" }"), "is not supported"),
		expectErr(mysqlMain("volume_size = 20\nconfigs = { wal_segment_size = \"32\" }"), "configuration template"),
		resource.TestStep{Config: template + mysqlMain(extra+"configs = { random_page_cost = \"2.0\" }"), Check: mysqlAttr("configs.random_page_cost", "2.0")},
		expectErr(template+mysqlMain(extra+"configs = { max_connections = \"200\" }"), "allow_config_restart"),
		resource.TestStep{Config: template + mysqlMain(extra+"allow_config_restart = true\nconfigs = { max_connections = \"200\" }"),
			Check: resource.ComposeTestCheckFunc(mysqlAttr("configs.max_connections", "200"), f.expectCalls("POST mysql/cluster", 1))},
	)
}

func TestManagedMysqlInstanceRestore(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	source := mysqlMain("volume_size = 40\nenable_mtls = true")
	restored := func(extra string) string {
		return source + mysqlConfig("copy", "my-copy", fakeLargeFlavor, extra+`
  restore {
    source_instance_id = cmccloudv2_managed_mysql_instance.main.id
    backup_name        = "b1"
  }`)
	}
	const copyName = "cmccloudv2_managed_mysql_instance.copy"
	f.test(t,
		resource.TestStep{Config: source},
		resource.TestStep{
			Config: restored("volume_size = 60\nenable_mtls = true\nretention_max_age = 7\ntags {\n key = \"a\"\n value = \"b\"\n}"),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(copyName, "flavor_id", fakeLargeFlavor), resource.TestCheckResourceAttr(copyName, "volume_size", "60"),
				resource.TestCheckResourceAttr(copyName, "retention_max_age", "7"), resource.TestCheckResourceAttr(copyName, "tags.#", "1"),
				resource.TestCheckResourceAttr(copyName, "proxy_domain", "my-copy-x1y2.internal"), f.expectCalls("/backup/restore_to_new", 1),
			),
		},
		// khối restore bỏ được mà không tạo lại instance
		resource.TestStep{
			Config: source + mysqlConfig("copy", "my-copy", fakeLargeFlavor, "volume_size = 60\nenable_mtls = true\nretention_max_age = 7"),
			Check:  resource.ComposeTestCheckFunc(f.expectCalls("/backup/restore_to_new", 1), f.expectCalls("POST mysql/cluster", 1)),
		},
	)
}

func TestManagedMysqlInstanceRestoreInvalid(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	source := mysqlMain("volume_size = 40\nenable_mtls = true")
	restored := func(extra string) string {
		return source + mysqlConfig("copy", "my-copy", fakeSmallFlavor, "volume_size = 40\n"+extra+"\nrestore {\nsource_instance_id = cmccloudv2_managed_mysql_instance.main.id\nbackup_name = \"b1\"\n}")
	}
	f.test(t,
		resource.TestStep{Config: source},
		expectErr(restored(""), "`enable_mtls` must be `true`"),
	)
	if count := f.countCalls("/backup/restore_to_new"); count != 0 {
		t.Errorf("restore was called %d times", count)
	}
}

func mysqlChildren(password, privileges, collation string) string {
	return mysqlMain("volume_size = 20") + fmt.Sprintf(`
data "cmccloudv2_managed_mysql_flavor" "large" {
  ram = 16
}
resource "cmccloudv2_managed_mysql_database" "orders" {
  instance_id = cmccloudv2_managed_mysql_instance.main.id
  name        = "message-codes"
  collation   = "%s"
}
resource "cmccloudv2_managed_mysql_user" "app" {
  instance_id       = cmccloudv2_managed_mysql_instance.main.id
  name              = "app"
  password          = "%s"
  global_privileges = ["PROCESS"]
  database_privilege {
    database   = cmccloudv2_managed_mysql_database.orders.name
    privileges = [%s]
  }
}
resource "cmccloudv2_managed_mysql_backup" "b1" {
  instance_id = cmccloudv2_managed_mysql_instance.main.id
  name        = "b1"
}
`, collation, password, privileges)
}

const mysqlPassword, mysqlCollation = "Abcdef123456!", "utf8mb4_unicode_ci"

func TestManagedMysqlChildren(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	const user, database, backup = "cmccloudv2_managed_mysql_user.app", "cmccloudv2_managed_mysql_database.orders", "cmccloudv2_managed_mysql_backup.b1"
	check := resource.TestCheckResourceAttr
	updated := mysqlChildren(mysqlPassword, `"SELECT"`, mysqlCollation)
	f.test(t,
		expectErr(mysqlChildren("Abcdef123456$", `"SELECT"`, mysqlCollation), "not allowed"),
		expectErr(mysqlChildren(mysqlPassword, `"select"`, mysqlCollation), "uppercase"),
		expectErr(mysqlChildren(mysqlPassword, `"SELECT"`, "latin1_swedish_ci"), "must start with"),
		resource.TestStep{
			Config: mysqlChildren(mysqlPassword, `"SELECT", "SHOW VIEW"`, mysqlCollation),
			Check: resource.ComposeTestCheckFunc(
				check("data.cmccloudv2_managed_mysql_flavor.large", "id", fakeLargeFlavor), check(database, "character_set", "utf8mb4"),
				check(user, "host", "%"), check(user, "database_privilege.#", "1"), check(backup, "status", "Succeeded"), check(backup, "created_at", "2026-01-02 00:00:00"),
			),
		},
		resource.TestStep{Config: updated, Check: resource.ComposeTestCheckFunc(f.expectCalls("/user", 1), f.expectCalls("/user/app/%", 1), func(*terraform.State) error {
			if password, sent := f.body("PUT %")["password"]; sent {
				return fmt.Errorf("unchanged password was sent: %v", password)
			}
			return nil
		})},
		resource.TestStep{Config: updated, ResourceName: user, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"password"}},
		resource.TestStep{Config: updated, ResourceName: database, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"character_set", "collation"}},
		resource.TestStep{Config: updated, ResourceName: backup, ImportState: true, ImportStateVerify: true},
		// đổi collation => tạo lại database
		resource.TestStep{Config: mysqlChildren(mysqlPassword, `"SELECT"`, "utf8mb4_bin"), Check: resource.ComposeTestCheckFunc(
			check(database, "collation", "utf8mb4_bin"), f.expectCalls("/database", 2))},
	)
	if len(f.users) != 0 {
		t.Errorf("users were not deleted: %v", f.users)
	}
}

func TestManagedMysqlUserUpdateFailed(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	fail := func(value string) func() {
		return func() {
			f.Lock()
			defer f.Unlock()
			f.failJob = value
		}
	}
	changed := mysqlChildren("Changed123456!", `"SELECT"`, mysqlCollation)
	failing := expectErr(changed, "update failed on purpose")
	failing.PreConfig = fail("user_update")
	f.test(t,
		resource.TestStep{Config: mysqlChildren(mysqlPassword, `"SELECT"`, mysqlCollation)},
		failing,
		// lần apply sau vẫn phải gửi mật khẩu mới
		resource.TestStep{PreConfig: fail(""), Config: changed, Check: func(*terraform.State) error {
			if password := f.body("PUT %")["password"]; password != "Changed123456!" {
				return fmt.Errorf("password = %v", password)
			}
			return nil
		}},
	)
}

// region chưa bật api user trả về 404, không được hiểu là user đã bị xóa
func TestManagedMysqlUserNotAvailable(t *testing.T) {
	f := newFakePostgresqlAPI(t)
	f.failJob = "user_disabled"
	f.test(t, expectErr(mysqlChildren(mysqlPassword, `"SELECT"`, mysqlCollation), "not available in this region"))
}

// sau khi import, character_set và collation trống trong state: không được tạo lại database
func TestManagedMysqlDatabaseImportedDiff(t *testing.T) {
	r := resourceManagedMysqlDatabase()
	attributes := map[string]string{"id": "x", "instance_id": fakeSubnetId, "name": "orders"}
	plan := func(collation string) *terraform.InstanceDiff {
		diff, err := r.Diff(&terraform.InstanceState{ID: "x", Attributes: attributes},
			terraform.NewResourceConfigRaw(fakeObject{"instance_id": fakeSubnetId, "name": "orders", "collation": collation}), nil)
		if err != nil {
			t.Fatal(err)
		}
		return diff
	}
	if diff := plan("utf8mb4_bin"); diff == nil || diff.RequiresNew() {
		t.Errorf("unexpected diff after import: %v", diff)
	}
	attributes["character_set"], attributes["collation"] = "utf8mb4", mysqlCollation
	if diff := plan("utf8mb4_bin"); diff == nil || !diff.RequiresNew() {
		t.Errorf("changing collation must create a new database: %v", diff)
	}
}
