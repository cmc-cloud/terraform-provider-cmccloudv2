package gocmcapiv2

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ManagedDatabaseService gồm các api giống nhau giữa các dịch vụ database (api /<service> và /db2/configuration/<service>)
type ManagedDatabaseService interface {
	GetState(id string) (ManagedDatabaseState, error)
	Sync(id string) error
	Create(params map[string]interface{}) (CreateResponse, error)
	Delete(id string) error
	SetTags(id string, tags []interface{}) error
	GetConfig(id string) (ManagedDatabaseInstanceConfig, error)
	UpdateConfig(id string, configs map[string]interface{}) error
	ListFlavors() ([]ManagedDatabaseFlavor, error)
	ListVersions() ([]ManagedDatabaseVersion, error)
	DeleteDatabase(id string, name string) error
	GetBackup(id string, name string) (ManagedDatabaseBackup, error)
	CreateBackup(id string, name string) (CreateResponse, error)
	DeleteBackup(id string, name string) error
	GetConfigTemplate(id string) (ManagedDatabaseConfigTemplate, error)
	ListConfigTemplates(name string) ([]ManagedDatabaseConfigTemplate, error)
	CreateConfigTemplate(params map[string]interface{}) (CreateResponse, error)
	UpdateConfigTemplate(id string, params map[string]interface{}) error
	DeleteConfigTemplate(id string) error
	GetConfigOptions() ([]ManagedDatabaseConfigField, error)
}

// ManagedDatabaseState là trạng thái của instance và của job đang chạy trên instance
type ManagedDatabaseState struct {
	Status    string `json:"status"`
	TaskState string `json:"task_state"`
	TaskError string `json:"task_error"`
}

type managedDatabase struct {
	client        *Client
	service       string         // tên dịch vụ trong đường dẫn api
	notFoundRegex *regexp.Regexp // backend trả http 400 (không phải 404) khi không tìm thấy tài nguyên
}

func (s *managedDatabase) configPath() string {
	return "db2/configuration/" + s.service
}

func (s *managedDatabase) GetState(id string) (ManagedDatabaseState, error) {
	var obj ManagedDatabaseState
	err := s.get(s.instancePath(id), nil, &obj)
	return obj, err
}

// FlexInt nhận cả số, chuỗi số ("70") và null
type FlexInt int

// UnmarshalJSON implements json.Unmarshaler
func (f *FlexInt) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(strings.Trim(string(b), `"`))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("invalid number %s", string(b))
	}
	*f = FlexInt(n)
	return nil
}

// FlexBool nhận true/false, 0/1, "true"/"1" và null
type FlexBool bool

// UnmarshalJSON implements json.Unmarshaler
func (f *FlexBool) UnmarshalJSON(b []byte) error {
	s := strings.ToLower(strings.Trim(string(b), `"`))
	*f = s == "true" || s == "1"
	return nil
}

// FlexString giữ nguyên cách viết của số (không đổi sang float), mảng được nối bằng dấu phẩy
type FlexString string

// UnmarshalJSON implements json.Unmarshaler
func (f *FlexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	switch {
	case s == "null":
		*f = ""
	case s == "true":
		*f = "on"
	case s == "false":
		*f = "off"
	case strings.HasPrefix(s, `"`):
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = FlexString(v)
	case strings.HasPrefix(s, "["):
		var items []FlexString
		if err := json.Unmarshal(b, &items); err != nil {
			return err
		}
		values := make([]string, len(items))
		for i, item := range items {
			values[i] = string(item)
		}
		*f = FlexString(strings.Join(values, ","))
	default:
		*f = FlexString(s)
	}
	return nil
}

// ManagedDatabaseConfigField là metadata (và giá trị đang chạy, nếu đọc từ instance) của một config
type ManagedDatabaseConfigField struct {
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Format        string     `json:"format"`
	Unit          string     `json:"unit"`
	ApplyMode     string     `json:"apply_mode"`
	Bootstrap     FlexBool   `json:"bootstrap"`
	BootstrapOnly FlexBool   `json:"bootstrap_only"`
	Current       FlexString `json:"current"`
}

type ManagedDatabaseInstanceConfig struct {
	Fields []ManagedDatabaseConfigField `json:"fields"`
}

type ManagedDatabaseFlavor struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Vcpus       FlexInt `json:"vcpus"`
	RAM         FlexInt `json:"ram"` // GiB
	Description string  `json:"description"`
}

type ManagedDatabaseVersion struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ManagedDatabaseBackup struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Created   string `json:"created"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

type ManagedDatabaseConfigTemplate struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Config      map[string]FlexString `json:"config"`
	CreatedAt   string                `json:"created_at"`
}

func (s *managedDatabase) wrapError(err error) error {
	if err != nil && s.notFoundRegex.MatchString(err.Error()) {
		return fmt.Errorf("%v: %w", err, ErrNotFound)
	}
	return err
}

func (s *managedDatabase) instancePath(id string, parts ...string) string {
	path := s.service + "/cluster/" + url.PathEscape(id)
	for _, part := range parts {
		path += "/" + url.PathEscape(part)
	}
	return path
}

func (s *managedDatabase) get(path string, params map[string]string, result interface{}) error {
	jsonStr, err := s.client.Get(path, params)
	if err != nil {
		return s.wrapError(err)
	}
	return json.Unmarshal([]byte(jsonStr), result)
}

func (s *managedDatabase) action(res ActionResponse, err error) error {
	if err != nil {
		return s.wrapError(err)
	}
	if !res.Success {
		return fmt.Errorf("the api reported that the request was not successful")
	}
	return nil
}

// Sync yêu cầu backend cập nhật lại thông tin của instance (dung lượng, autoscaling...) từ hệ thống bên dưới.
// Chỉ api danh sách mới đồng bộ, api chi tiết đọc lại dữ liệu đã lưu
func (s *managedDatabase) Sync(id string) error {
	_, err := s.client.Get(s.service+"/cluster", map[string]string{"id": id})
	return err
}

func (s *managedDatabase) create(path string, params map[string]interface{}) (CreateResponse, error) {
	res, err := s.client.PerformCreate(path, params)
	if err == nil && res.ID == "" {
		err = fmt.Errorf("the api did not return the id of the new resource")
	}
	return res, s.wrapError(err)
}

func (s *managedDatabase) Create(params map[string]interface{}) (CreateResponse, error) {
	return s.create(s.service+"/cluster", params)
}

func (s *managedDatabase) Delete(id string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id)))
}

// SetTags thay toàn bộ tags của instance, danh sách rỗng = xóa hết tags
func (s *managedDatabase) SetTags(id string, tags []interface{}) error {
	return s.action(s.client.PerformUpdate("tag/mapping", map[string]interface{}{
		"resource_id":   id,
		"resource_type": strings.ToUpper(s.service),
		"tags":          tags,
	}))
}

func (s *managedDatabase) GetConfig(id string) (ManagedDatabaseInstanceConfig, error) {
	var obj ManagedDatabaseInstanceConfig
	err := s.get(s.configPath()+"/cluster/"+url.PathEscape(id), nil, &obj)
	return obj, err
}

func (s *managedDatabase) UpdateConfig(id string, configs map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.configPath()+"/cluster/"+url.PathEscape(id), map[string]interface{}{"configs": configs}))
}

func (s *managedDatabase) ListFlavors() ([]ManagedDatabaseFlavor, error) {
	items := make([]ManagedDatabaseFlavor, 0)
	err := s.get(s.service+"/flavor", nil, &items)
	return items, err
}

func (s *managedDatabase) ListVersions() ([]ManagedDatabaseVersion, error) {
	items := make([]ManagedDatabaseVersion, 0)
	err := s.get(s.service+"/version", nil, &items)
	return items, err
}

func (s *managedDatabase) DeleteDatabase(id string, name string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id, "database", name)))
}

// GetBackup tìm theo tên trong danh sách, vì api chi tiết không trả về backup đang tạo
func (s *managedDatabase) GetBackup(id string, name string) (ManagedDatabaseBackup, error) {
	items := make([]ManagedDatabaseBackup, 0)
	if err := s.get(s.instancePath(id, "backup"), nil, &items); err != nil {
		return ManagedDatabaseBackup{}, err
	}
	for _, item := range items {
		if item.Name == name {
			return item, nil
		}
	}
	return ManagedDatabaseBackup{}, fmt.Errorf("backup `%s` not found: %w", name, ErrNotFound)
}

func (s *managedDatabase) CreateBackup(id string, name string) (CreateResponse, error) {
	return s.create(s.instancePath(id, "backup"), map[string]interface{}{"name": name})
}

func (s *managedDatabase) DeleteBackup(id string, name string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id, "backup", name)))
}

func (s *managedDatabase) GetConfigTemplate(id string) (ManagedDatabaseConfigTemplate, error) {
	var obj ManagedDatabaseConfigTemplate
	err := s.get(s.configPath()+"/"+url.PathEscape(id), nil, &obj)
	return obj, err
}

func (s *managedDatabase) ListConfigTemplates(name string) ([]ManagedDatabaseConfigTemplate, error) {
	items := make([]ManagedDatabaseConfigTemplate, 0)
	err := s.get(s.configPath(), map[string]string{"name": name}, &items)
	return items, err
}

func (s *managedDatabase) CreateConfigTemplate(params map[string]interface{}) (CreateResponse, error) {
	return s.create(s.configPath(), params)
}

func (s *managedDatabase) UpdateConfigTemplate(id string, params map[string]interface{}) error {
	// api này trả về {id} thay vì {success}
	_, err := s.client.Put(s.configPath()+"/"+url.PathEscape(id), params)
	return s.wrapError(err)
}

func (s *managedDatabase) DeleteConfigTemplate(id string) error {
	return s.action(s.client.PerformDelete(s.configPath() + "/" + url.PathEscape(id)))
}

func (s *managedDatabase) GetConfigOptions() ([]ManagedDatabaseConfigField, error) {
	var obj ManagedDatabaseInstanceConfig
	err := s.get(s.configPath()+"/options", nil, &obj)
	return obj.Fields, err
}
