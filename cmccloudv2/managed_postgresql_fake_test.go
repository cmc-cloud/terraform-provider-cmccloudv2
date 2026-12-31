package cmccloudv2

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/terraform"
)

type fakeObject = map[string]interface{}

const (
	fakeSubnetId    = "11111111-1111-1111-1111-111111111111"
	fakeSmallFlavor = "22222222-2222-2222-2222-222222222222"
	fakeLargeFlavor = "33333333-3333-3333-3333-333333333333"
)

// fakePostgresqlAPI giả lập api /postgresql và /db2/configuration/postgresql.
// Giống backend thật: thao tác tạo job chạy ngầm và mọi thay đổi bị từ chối khi job chưa xong
type fakePostgresqlAPI struct {
	sync.Mutex
	server    *httptest.Server
	nextId    int
	instances map[string]fakeObject
	configs   map[string]map[string]string // giá trị đang chạy của từng instance
	jobs      map[string]int               // số lần GET còn lại cho tới khi job xong
	databases map[string]map[string]string // instance => database => owner
	roles     map[string]map[string]fakeObject
	privs     map[string]string
	backups   map[string][]fakeObject
	templates map[string]fakeObject
	calls     []string
	bodies    map[string]fakeObject // body cuối cùng của từng api
	users     map[string]fakeObject // MySQL: instance/name/host => user
	failJob   string                // api có đường dẫn kết thúc bằng chuỗi này sẽ có job thất bại
}

// đặt 1 lần cho cả package vì các test chạy song song
func init() {
	managedDatabaseWaitDelay, managedDatabaseWaitPoll = time.Millisecond, 4*time.Millisecond
}

// newFakePostgresqlAPI cũng cho test chạy song song với các test khác
func newFakePostgresqlAPI(t *testing.T) *fakePostgresqlAPI {
	t.Parallel()
	f := &fakePostgresqlAPI{
		instances: map[string]fakeObject{}, configs: map[string]map[string]string{}, jobs: map[string]int{},
		databases: map[string]map[string]string{}, roles: map[string]map[string]fakeObject{}, privs: map[string]string{},
		backups: map[string][]fakeObject{}, templates: map[string]fakeObject{}, bodies: map[string]fakeObject{}, users: map[string]fakeObject{},
	}
	f.server = httptest.NewServer(f)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakePostgresqlAPI) providerConfig() string {
	return fmt.Sprintf("provider \"cmccloudv2\" {\n api_endpoint = %q\n api_key = \"k\"\n project_id = \"p\"\n region_id = \"r\"\n}\n", f.server.URL)
}

func (f *fakePostgresqlAPI) test(t *testing.T, steps ...resource.TestStep) {
	for i := range steps {
		if steps[i].Config != "" {
			steps[i].Config = f.providerConfig() + steps[i].Config
		}
	}
	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]terraform.ResourceProvider{"cmccloudv2": Provider()},
		Steps:     steps,
	})
}

func (f *fakePostgresqlAPI) uuid() string {
	f.nextId++
	return fmt.Sprintf("aaaaaaaa-0000-0000-0000-%012d", f.nextId)
}

func (f *fakePostgresqlAPI) countCalls(call string) int {
	f.Lock()
	defer f.Unlock()
	count := 0
	for _, c := range f.calls {
		if strings.HasSuffix(c, call) {
			count++
		}
	}
	return count
}

func (f *fakePostgresqlAPI) body(call string) fakeObject {
	f.Lock()
	defer f.Unlock()
	return f.bodies[call]
}

// only trả về instance duy nhất
func (f *fakePostgresqlAPI) only() fakeObject {
	for _, c := range f.instances {
		return c
	}
	return nil
}

var fakeFields = []fakeObject{
	{"name": "max_connections", "type": "int", "apply_mode": "rolling_restart"},
	{"name": "work_mem", "type": "int", "unit": "kB", "apply_mode": "reload"},
	{"name": "maintenance_work_mem", "type": "string", "apply_mode": "reload"},
	{"name": "random_page_cost", "type": "number", "apply_mode": "reload"},
	{"name": "client_min_messages", "type": "enum", "apply_mode": "reload", "description": "error code"},
	{"name": "shared_buffers", "type": "int", "apply_mode": "rolling_restart"},
	{"name": "wal_segment_size", "type": "int", "bootstrap": true},
	{"name": "statement_timeout", "type": "int", "unit": "ms", "apply_mode": "reload"},
	{"name": "lock_timeout", "type": "int", "unit": "ms", "apply_mode": "reload"},
	{"name": "idle_in_transaction_session_timeout", "type": "int", "unit": "ms", "apply_mode": "reload"},
	{"name": "log_min_duration_statement", "type": "int", "unit": "ms", "apply_mode": "reload"},
}

var fakeMsSettings = []string{"statement_timeout", "lock_timeout", "idle_in_transaction_session_timeout", "log_min_duration_statement"}

func (f *fakePostgresqlAPI) flavorRAM(id interface{}) int {
	if id == fakeLargeFlavor {
		return 16
	}
	return 4
}

func (f *fakePostgresqlAPI) newInstance(values fakeObject) string {
	id := f.uuid()
	values["id"] = id
	values["status"] = "creating"
	values["support_configuration"] = true
	values["created"] = "2026-01-01 00:00:00"
	f.instances[id] = values
	f.configs[id] = map[string]string{
		"max_connections": fmt.Sprint(values["max_connections"]), "random_page_cost": "4", "client_min_messages": "notice",
		"work_mem": fmt.Sprint(int(values["work_mem"].(float64)) * 1024), "maintenance_work_mem": fmt.Sprintf("%vMB", values["maintenance_work_mem"]),
		"shared_buffers": "1000", "wal_segment_size": "16",
	}
	for _, name := range fakeMsSettings {
		f.configs[id][name] = fmt.Sprint(values[name])
	}
	f.databases[id] = map[string]string{}
	f.roles[id] = map[string]fakeObject{"admin": {"name": "admin", "canlogin": true, "connection_limit": -1}}
	f.jobs[id] = 2
	return id
}

func (f *fakePostgresqlAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	body := fakeObject{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	path := strings.Trim(r.URL.Path, "/")
	code, result := f.handle(r.Method, strings.Split(path, "/"), body, r.URL.Query().Get("id"), r.URL.Query().Get("name"))
	if r.Method != "GET" {
		f.calls = append(f.calls, r.Method+" "+path)
		f.bodies[r.Method+" "+path[strings.LastIndex(path, "/")+1:]] = body
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if code >= 400 {
		result = fakeObject{"error": fakeObject{"code": code, "message": result}}
	}
	_ = json.NewEncoder(w).Encode(result)
}

func (f *fakePostgresqlAPI) handle(method string, p []string, body fakeObject, queryId, queryName string) (int, interface{}) {
	ok := fakeObject{"success": true}
	switch {
	case p[0] == "tag":
		f.instances[body["resource_id"].(string)]["tags"] = body["tags"]
		return 200, ok
	case p[0] == "db2":
		return f.handleConfig(method, p[3:], body, queryName)
	case p[0] == "mysql":
		return f.handleMysql(method, p[1:], body)
	case p[1] == "flavor":
		return 200, []fakeObject{
			{"id": fakeSmallFlavor, "name": "pg.small", "vcpus": 2, "ram": 4},
			{"id": fakeLargeFlavor, "name": "pg.large", "vcpus": 4, "ram": "16"},
		}
	case p[1] == "version":
		return 200, []fakeObject{{"id": "16.16", "name": "16.16"}, {"id": "17.12", "name": "17.12"}}
	case len(p) == 2 && method == "GET":
		return 200, []fakeObject{}
	case len(p) == 2:
		if _, sent := body["max_connections"]; !sent {
			body["max_connections"] = float64(100)
		}
		for key, value := range map[string]float64{"work_mem": 32, "maintenance_work_mem": 64} {
			if _, sent := body[key]; !sent {
				body[key] = value
			}
		}
		body["ram"] = f.flavorRAM(body["flavor_id"])
		for key, suffix := range map[string]string{"readwrite_domain": "-rw.internal", "readonly_domain": "-ro.internal"} {
			if body[key] == "" {
				body[key] = body["name"].(string) + suffix
			}
			body["pg_"+key] = body[key]
		}
		id := f.newInstance(body)
		if template, found := f.templates[fmt.Sprint(body["config_template_id"])]; found {
			for name, value := range template["config"].(fakeObject) {
				f.configs[id][name] = value.(string)
			}
		}
		return 200, fakeObject{"id": id}
	}

	id := p[2]
	c, found := f.instances[id]
	if !found {
		return 400, "Instance not found"
	}
	if len(p) == 3 {
		if method == "DELETE" {
			f.jobs[id] = 1
			c["deleting"] = true
			return 200, ok
		}
		return f.getInstance(id, c)
	}
	if method != "GET" && f.jobs[id] > 0 {
		return 400, "You can not perform this action on this `POSTGRESQL` until the action finished"
	}
	startJob := func() {
		f.jobs[id] = 2
		delete(c, "task_error")
		if f.failJob != "" && p[len(p)-1] == f.failJob {
			c["next_error"] = "job failed on purpose"
		}
	}
	switch p[3] {
	case "resize":
		c["flavor_id"], c["ram"] = body["flavor_id"], f.flavorRAM(body["flavor_id"])
		startJob()
	case "resize_volume":
		if body["volume_size"].(float64) < toFloat(c["volume_size"]) || body["wal_storage_size"].(float64) < toFloat(c["wal_storage_size"]) {
			return 400, "You can't decrease volume size"
		}
		c["volume_size"], c["wal_storage_size"] = body["volume_size"], body["wal_storage_size"]
		startJob()
	case "storage_autoscaling", "backup_policy", "update_settings":
		for key, value := range body {
			c[key] = value
		}
		if p[3] == "update_settings" {
			f.configs[id]["work_mem"] = fmt.Sprint(int(body["work_mem"].(float64)) * 1024)
			f.configs[id]["maintenance_work_mem"] = fmt.Sprintf("%vMB", body["maintenance_work_mem"])
			for _, name := range fakeMsSettings {
				f.configs[id][name] = fmt.Sprint(body[name])
			}
		}
		startJob()
	case "database":
		return f.handleDatabase(method, id, p[4:], body)
	case "role":
		return f.handleRole(method, id, p[4:], body)
	case "backup":
		switch {
		case method == "GET":
			return 200, f.backups[id]
		case method == "DELETE":
			f.backups[id] = nil
			return 200, ok
		case len(p) == 5: // restore
			source := fakeObject{}
			for key, value := range c {
				source[key] = value
			}
			name := body["new_name"].(string)
			source["name"], source["tags"] = name, nil
			source["pg_readwrite_domain"], source["pg_readonly_domain"] = name+"-rw.internal", name+"-ro.internal"
			return 200, fakeObject{"id": f.newInstance(source), "success": true}
		}
		f.backups[id] = append(f.backups[id], fakeObject{"name": body["name"], "status": "completed", "start_time": "s", "end_time": "e"})
		startJob()
		return 200, fakeObject{"id": f.uuid()}
	}
	return 200, ok
}

func toFloat(v interface{}) float64 {
	var f float64
	_, _ = fmt.Sscan(fmt.Sprint(v), &f)
	return f
}

func (f *fakePostgresqlAPI) getInstance(id string, c fakeObject) (int, interface{}) {
	result := fakeObject{}
	for key, value := range c {
		result[key] = value
	}
	if f.jobs[id] > 0 {
		f.jobs[id]--
		if c["status"] != "creating" {
			result["task_state"] = "processing"
		}
		return 200, result
	}
	if c["deleting"] == true {
		delete(f.instances, id)
		return 400, "Instance not found"
	}
	if c["status"] == "creating" {
		c["status"] = "active"
	}
	if c["next_error"] != nil {
		c["task_error"] = c["next_error"]
		delete(c, "next_error")
	}
	result["status"], result["task_error"] = c["status"], c["task_error"]
	return 200, result
}

func (f *fakePostgresqlAPI) handleDatabase(method, id string, p []string, body fakeObject) (int, interface{}) {
	if method == "POST" {
		if _, found := f.roles[id][body["owner"].(string)]; !found {
			return 400, "owner does not exist"
		}
		f.databases[id][body["name"].(string)] = body["owner"].(string)
		return 200, fakeObject{"id": body["name"]}
	}
	owner, found := f.databases[id][p[0]]
	if !found {
		return 400, "Database `" + p[0] + "` not found"
	}
	if method == "DELETE" {
		delete(f.databases[id], p[0])
		return 200, fakeObject{"success": true}
	}
	return 200, fakeObject{"name": p[0], "owner": owner}
}

func (f *fakePostgresqlAPI) handleRole(method, id string, p []string, body fakeObject) (int, interface{}) {
	ok := fakeObject{"success": true}
	set := func(name string) {
		f.roles[id][name] = fakeObject{"name": name, "canlogin": body["can_login"], "inherit": body["inherit"], "createrole": body["create_role"],
			"createdb": body["create_db"], "bypassrls": body["bypass_rls"], "replication": body["replication"],
			"connection_limit": body["connection_limit"], "member_of": body["member_of"]}
	}
	if method == "POST" {
		set(body["name"].(string))
		return 200, ok
	}
	role, found := f.roles[id][p[0]]
	if !found {
		return 400, "Role `" + p[0] + "` not found"
	}
	if len(p) == 2 {
		if method == "PUT" {
			database := body["database"].(string)
			f.privs[p[0]+"/"+database] = body["privilege"].(string)
			if body["privilege"] == "owner" {
				f.databases[id][database] = p[0]
			}
			return 200, ok
		}
		items := []fakeObject{}
		for key, privilege := range f.privs {
			if parts := strings.Split(key, "/"); parts[0] == p[0] {
				items = append(items, fakeObject{"database": parts[1], "privilege": privilege})
			}
		}
		return 200, items
	}
	switch method {
	case "PUT":
		set(p[0])
		return 200, ok
	case "DELETE":
		delete(f.roles[id], p[0])
		return 200, ok
	}
	return 200, role
}

func (f *fakePostgresqlAPI) handleConfig(method string, p []string, body fakeObject, queryName string) (int, interface{}) {
	ok := fakeObject{"success": true}
	switch {
	case len(p) == 0 && method == "POST":
		id := f.uuid()
		body["id"] = id
		f.templates[id] = body
		return 200, fakeObject{"id": id}
	case len(p) == 0:
		items := []fakeObject{}
		for _, template := range f.templates {
			if strings.Contains(template["name"].(string), queryName) {
				items = append(items, fakeObject{"id": template["id"], "name": template["name"]})
			}
		}
		return 200, items
	case p[0] == "options":
		return 200, fakeObject{"fields": fakeFields}
	case p[0] == "cluster" && method == "GET":
		fields := []fakeObject{}
		for _, field := range fakeFields {
			item := fakeObject{"current": f.configs[p[1]][field["name"].(string)]}
			for key, value := range field {
				item[key] = value
			}
			fields = append(fields, item)
		}
		return 200, fakeObject{"fields": fields}
	case p[0] == "cluster":
		if f.jobs[p[1]] > 0 {
			return 400, "You can not perform this action on this `POSTGRESQL` until the action finished"
		}
		for name, value := range body["configs"].(fakeObject) {
			f.configs[p[1]][name] = value.(string)
		}
		f.jobs[p[1]] = 2
		return 200, ok
	}
	template, found := f.templates[p[0]]
	if !found {
		return 404, "Configuration template not found"
	}
	switch method {
	case "PUT":
		body["id"] = p[0]
		f.templates[p[0]] = body
		return 200, fakeObject{"id": p[0]}
	case "DELETE":
		delete(f.templates, p[0])
		return 200, ok
	}
	return 200, template
}
