package gocmcapiv2

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ManagedPostgresqlService quản lý PostgreSQL Instance (api /postgresql) và configuration template (api /db2/configuration/postgresql)
type ManagedPostgresqlService interface {
	Get(id string) (ManagedPostgresqlInstance, error)
	Sync(id string) error
	Create(params map[string]interface{}) (CreateResponse, error)
	Restore(sourceId string, params map[string]interface{}) (CreateResponse, error)
	Delete(id string) error
	Resize(id string, flavorId string) error
	ResizeVolume(id string, volumeSize int, walStorageSize int) error
	UpdateStorageAutoscaling(id string, params map[string]interface{}) error
	UpdateBackupPolicy(id string, params map[string]interface{}) error
	UpdateSettings(id string, params map[string]interface{}) error
	SetTags(id string, tags []interface{}) error
	GetConfig(id string) (ManagedPostgresqlInstanceConfig, error)
	UpdateConfig(id string, configs map[string]interface{}) error

	ListFlavors() ([]ManagedPostgresqlFlavor, error)
	ListVersions() ([]ManagedPostgresqlVersion, error)

	GetDatabase(id string, name string) (ManagedPostgresqlDatabase, error)
	CreateDatabase(id string, name string, owner string) error
	DeleteDatabase(id string, name string) error

	GetRole(id string, name string) (ManagedPostgresqlRole, error)
	CreateRole(id string, params map[string]interface{}) error
	UpdateRole(id string, name string, params map[string]interface{}) error
	DeleteRole(id string, name string) error
	GetPrivilege(id string, role string, database string) (string, error)
	SetPrivilege(id string, role string, database string, privilege string) error

	GetBackup(id string, name string) (ManagedPostgresqlBackup, error)
	CreateBackup(id string, name string) (CreateResponse, error)
	DeleteBackup(id string, name string) error

	GetConfigTemplate(id string) (ManagedPostgresqlConfigTemplate, error)
	ListConfigTemplates(name string) ([]ManagedPostgresqlConfigTemplate, error)
	CreateConfigTemplate(params map[string]interface{}) (CreateResponse, error)
	UpdateConfigTemplate(id string, params map[string]interface{}) error
	DeleteConfigTemplate(id string) error
	GetConfigOptions() ([]ManagedPostgresqlConfigField, error)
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

type ManagedPostgresqlInstance struct {
	ID                              string   `json:"id"`
	Name                            string   `json:"name"`
	BillingMode                     string   `json:"billing_mode"`
	Version                         string   `json:"version"`
	DeploymentModel                 string   `json:"deployment_model"`
	FlavorID                        string   `json:"flavor_id"`
	RAM                             FlexInt  `json:"ram"`
	VolumeSize                      FlexInt  `json:"volume_size"`
	WalStorageSize                  FlexInt  `json:"wal_storage_size"`
	LbSubnetID                      string   `json:"lb_subnet_id"`
	EnableLbInternal                FlexBool `json:"enable_lb_internal"`
	EnableBackup                    FlexBool `json:"enable_backup"`
	BackupCreationCron              string   `json:"backup_creation_cron"`
	RetentionMaxAge                 FlexInt  `json:"rentation_max_age"`
	EnablePitr                      FlexBool `json:"enable_pitr"`
	EnableTimescale                 FlexBool `json:"enable_timescale"`
	EnableAudit                     FlexBool `json:"enable_audit"`
	EnableLogConnections            FlexBool `json:"enable_log_connections"`
	EnableLogDisconnections         FlexBool `json:"enable_log_disconnections"`
	EnableStorageAutoscaling        FlexBool `json:"enable_storage_autoscaling"`
	StorageAutoscalingThreshold     FlexInt  `json:"storage_autoscaling_threshold"`
	StorageAutoscalingIncrement     FlexInt  `json:"storage_autoscaling_increment"`
	StorageAutoscalingMax           FlexInt  `json:"storage_autoscaling_max"`
	EnableWalStorageAutoscaling     FlexBool `json:"enable_wal_storage_autoscaling"`
	WalStorageAutoscalingThreshold  FlexInt  `json:"wal_storage_autoscaling_threshold"`
	WalStorageAutoscalingIncrement  FlexInt  `json:"wal_storage_autoscaling_increment"`
	WalStorageAutoscalingMax        FlexInt  `json:"wal_storage_autoscaling_max"`
	StatementTimeout                FlexInt  `json:"statement_timeout"`
	LockTimeout                     FlexInt  `json:"lock_timeout"`
	IdleInTransactionSessionTimeout FlexInt  `json:"idle_in_transaction_session_timeout"`
	LogMinDurationStatement         FlexInt  `json:"log_min_duration_statement"`
	WorkMem                         FlexInt  `json:"work_mem"`
	MaintenanceWorkMem              FlexInt  `json:"maintenance_work_mem"`
	MaxConnections                  FlexInt  `json:"max_connections"`
	ReadwriteIP                     string   `json:"pg_readwrite_ip"`
	ReadonlyIP                      string   `json:"pg_readonly_ip"`
	ReadwriteDomain                 string   `json:"pg_readwrite_domain"`
	ReadonlyDomain                  string   `json:"pg_readonly_domain"`
	Mtls                            string   `json:"mtls"`
	StorageEncryption               FlexBool `json:"storage_encryption"`
	ConfigTemplateID                string   `json:"config_template_id"`
	SupportConfiguration            FlexBool `json:"support_configuration"`
	Status                          string   `json:"status"`
	TaskState                       string   `json:"task_state"`
	TaskError                       string   `json:"task_error"`
	Created                         string   `json:"created"`
	Tags                            []Tag    `json:"tags"`
}

// ManagedPostgresqlConfigField là metadata (và giá trị đang chạy, nếu đọc từ instance) của một config
type ManagedPostgresqlConfigField struct {
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Format        string     `json:"format"`
	Unit          string     `json:"unit"`
	ApplyMode     string     `json:"apply_mode"`
	Bootstrap     FlexBool   `json:"bootstrap"`
	BootstrapOnly FlexBool   `json:"bootstrap_only"`
	Current       FlexString `json:"current"`
}

// IsBootstrap cho biết config chỉ đặt được khi tạo instance
func (f ManagedPostgresqlConfigField) IsBootstrap() bool {
	return bool(f.Bootstrap) || bool(f.BootstrapOnly) || f.ApplyMode == "bootstrap"
}

type ManagedPostgresqlInstanceConfig struct {
	Fields []ManagedPostgresqlConfigField `json:"fields"`
}

type ManagedPostgresqlFlavor struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Vcpus       FlexInt `json:"vcpus"`
	RAM         FlexInt `json:"ram"` // GiB
	Description string  `json:"description"`
}

type ManagedPostgresqlVersion struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ManagedPostgresqlDatabase struct {
	Name  string `json:"name"`
	Owner string `json:"owner"`
}

type ManagedPostgresqlRole struct {
	Name            string   `json:"name"`
	Inherit         FlexBool `json:"inherit"`
	CreateRole      FlexBool `json:"createrole"`
	CreateDB        FlexBool `json:"createdb"`
	CanLogin        FlexBool `json:"canlogin"`
	BypassRLS       FlexBool `json:"bypassrls"`
	Replication     FlexBool `json:"replication"`
	ConnectionLimit FlexInt  `json:"connection_limit"`
	MemberOf        []string `json:"member_of"`
}

type ManagedPostgresqlPrivilege struct {
	Database  string `json:"database"`
	Privilege string `json:"privilege"`
}

type ManagedPostgresqlBackup struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

type ManagedPostgresqlConfigTemplate struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Config      map[string]FlexString `json:"config"`
	CreatedAt   string                `json:"created_at"`
}

type managedPostgresql struct {
	client *Client
}

const (
	managedPostgresqlInstancePath = "postgresql/cluster"
	managedPostgresqlConfigPath   = "db2/configuration/postgresql"
)

// backend trả http 400 (không phải 404) khi không tìm thấy tài nguyên
var managedPostgresqlNotFoundRegex = regexp.MustCompile("(Instance not found|Invalid cluster id|(Database|Role) `[^`]*` not found)")

func (s *managedPostgresql) wrapError(err error) error {
	if err != nil && managedPostgresqlNotFoundRegex.MatchString(err.Error()) {
		return fmt.Errorf("%v: %w", err, ErrNotFound)
	}
	return err
}

func (s *managedPostgresql) instancePath(id string, parts ...string) string {
	path := managedPostgresqlInstancePath + "/" + url.PathEscape(id)
	for _, part := range parts {
		path += "/" + url.PathEscape(part)
	}
	return path
}

func (s *managedPostgresql) get(path string, params map[string]string, result interface{}) error {
	jsonStr, err := s.client.Get(path, params)
	if err != nil {
		return s.wrapError(err)
	}
	return json.Unmarshal([]byte(jsonStr), result)
}

func (s *managedPostgresql) action(res ActionResponse, err error) error {
	if err != nil {
		return s.wrapError(err)
	}
	if !res.Success {
		return fmt.Errorf("the api reported that the request was not successful")
	}
	return nil
}

func (s *managedPostgresql) Get(id string) (ManagedPostgresqlInstance, error) {
	var obj ManagedPostgresqlInstance
	err := s.get(s.instancePath(id), nil, &obj)
	return obj, err
}

// Sync yêu cầu backend cập nhật lại thông tin của instance (dung lượng, autoscaling...) từ hệ thống bên dưới.
// Chỉ api danh sách mới đồng bộ, api chi tiết đọc lại dữ liệu đã lưu
func (s *managedPostgresql) Sync(id string) error {
	_, err := s.client.Get(managedPostgresqlInstancePath, map[string]string{"id": id})
	return err
}

func (s *managedPostgresql) create(path string, params map[string]interface{}) (CreateResponse, error) {
	res, err := s.client.PerformCreate(path, params)
	if err == nil && res.ID == "" {
		err = fmt.Errorf("the api did not return the id of the new resource")
	}
	return res, s.wrapError(err)
}

func (s *managedPostgresql) Create(params map[string]interface{}) (CreateResponse, error) {
	return s.create(managedPostgresqlInstancePath, params)
}

func (s *managedPostgresql) Restore(sourceId string, params map[string]interface{}) (CreateResponse, error) {
	return s.create(s.instancePath(sourceId, "backup", "restore"), params)
}

func (s *managedPostgresql) Delete(id string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id)))
}

func (s *managedPostgresql) Resize(id string, flavorId string) error {
	return s.action(s.client.PerformAction(s.instancePath(id, "resize"), map[string]interface{}{"flavor_id": flavorId}))
}

func (s *managedPostgresql) ResizeVolume(id string, volumeSize int, walStorageSize int) error {
	return s.action(s.client.PerformAction(s.instancePath(id, "resize_volume"), map[string]interface{}{
		"volume_size":      volumeSize,
		"wal_storage_size": walStorageSize,
	}))
}

func (s *managedPostgresql) UpdateStorageAutoscaling(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "storage_autoscaling"), params))
}

func (s *managedPostgresql) UpdateBackupPolicy(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "backup_policy"), params))
}

func (s *managedPostgresql) UpdateSettings(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "update_settings"), params))
}

// SetTags thay toàn bộ tags của instance, danh sách rỗng = xóa hết tags
func (s *managedPostgresql) SetTags(id string, tags []interface{}) error {
	return s.action(s.client.PerformUpdate("tag/mapping", map[string]interface{}{
		"resource_id":   id,
		"resource_type": "POSTGRESQL",
		"tags":          tags,
	}))
}

func (s *managedPostgresql) GetConfig(id string) (ManagedPostgresqlInstanceConfig, error) {
	var obj ManagedPostgresqlInstanceConfig
	err := s.get(managedPostgresqlConfigPath+"/cluster/"+url.PathEscape(id), nil, &obj)
	return obj, err
}

func (s *managedPostgresql) UpdateConfig(id string, configs map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(managedPostgresqlConfigPath+"/cluster/"+url.PathEscape(id), map[string]interface{}{"configs": configs}))
}

func (s *managedPostgresql) ListFlavors() ([]ManagedPostgresqlFlavor, error) {
	items := make([]ManagedPostgresqlFlavor, 0)
	err := s.get("postgresql/flavor", nil, &items)
	return items, err
}

func (s *managedPostgresql) ListVersions() ([]ManagedPostgresqlVersion, error) {
	items := make([]ManagedPostgresqlVersion, 0)
	err := s.get("postgresql/version", nil, &items)
	return items, err
}

func (s *managedPostgresql) GetDatabase(id string, name string) (ManagedPostgresqlDatabase, error) {
	var obj ManagedPostgresqlDatabase
	err := s.get(s.instancePath(id, "database", name), nil, &obj)
	return obj, err
}

func (s *managedPostgresql) CreateDatabase(id string, name string, owner string) error {
	_, err := s.create(s.instancePath(id, "database"), map[string]interface{}{"name": name, "owner": owner})
	return err
}

func (s *managedPostgresql) DeleteDatabase(id string, name string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id, "database", name)))
}

func (s *managedPostgresql) GetRole(id string, name string) (ManagedPostgresqlRole, error) {
	var obj ManagedPostgresqlRole
	err := s.get(s.instancePath(id, "role", name), nil, &obj)
	return obj, err
}

func (s *managedPostgresql) CreateRole(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformAction(s.instancePath(id, "role"), params))
}

func (s *managedPostgresql) UpdateRole(id string, name string, params map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "role", name), params))
}

func (s *managedPostgresql) DeleteRole(id string, name string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id, "role", name)))
}

// GetPrivilege trả về quyền của role trên database, "none" nếu không có quyền
func (s *managedPostgresql) GetPrivilege(id string, role string, database string) (string, error) {
	items := make([]ManagedPostgresqlPrivilege, 0)
	if err := s.get(s.instancePath(id, "role", role, "privilege"), nil, &items); err != nil {
		return "", err
	}
	for _, item := range items {
		if item.Database == database {
			return item.Privilege, nil
		}
	}
	return "none", nil
}

func (s *managedPostgresql) SetPrivilege(id string, role string, database string, privilege string) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "role", role, "privilege"), map[string]interface{}{
		"database":  database,
		"privilege": privilege,
	}))
}

// GetBackup tìm theo tên trong danh sách, vì api chi tiết không trả về backup đang tạo
func (s *managedPostgresql) GetBackup(id string, name string) (ManagedPostgresqlBackup, error) {
	items := make([]ManagedPostgresqlBackup, 0)
	if err := s.get(s.instancePath(id, "backup"), nil, &items); err != nil {
		return ManagedPostgresqlBackup{}, err
	}
	for _, item := range items {
		if item.Name == name {
			return item, nil
		}
	}
	return ManagedPostgresqlBackup{}, fmt.Errorf("backup `%s` not found: %w", name, ErrNotFound)
}

func (s *managedPostgresql) CreateBackup(id string, name string) (CreateResponse, error) {
	return s.create(s.instancePath(id, "backup"), map[string]interface{}{"name": name})
}

func (s *managedPostgresql) DeleteBackup(id string, name string) error {
	return s.action(s.client.PerformDelete(s.instancePath(id, "backup", name)))
}

func (s *managedPostgresql) GetConfigTemplate(id string) (ManagedPostgresqlConfigTemplate, error) {
	var obj ManagedPostgresqlConfigTemplate
	err := s.get(managedPostgresqlConfigPath+"/"+url.PathEscape(id), nil, &obj)
	return obj, err
}

func (s *managedPostgresql) ListConfigTemplates(name string) ([]ManagedPostgresqlConfigTemplate, error) {
	items := make([]ManagedPostgresqlConfigTemplate, 0)
	err := s.get(managedPostgresqlConfigPath, map[string]string{"name": name}, &items)
	return items, err
}

func (s *managedPostgresql) CreateConfigTemplate(params map[string]interface{}) (CreateResponse, error) {
	return s.create(managedPostgresqlConfigPath, params)
}

func (s *managedPostgresql) UpdateConfigTemplate(id string, params map[string]interface{}) error {
	// api này trả về {id} thay vì {success}
	_, err := s.client.Put(managedPostgresqlConfigPath+"/"+url.PathEscape(id), params)
	return s.wrapError(err)
}

func (s *managedPostgresql) DeleteConfigTemplate(id string) error {
	return s.action(s.client.PerformDelete(managedPostgresqlConfigPath + "/" + url.PathEscape(id)))
}

func (s *managedPostgresql) GetConfigOptions() ([]ManagedPostgresqlConfigField, error) {
	var obj ManagedPostgresqlInstanceConfig
	err := s.get(managedPostgresqlConfigPath+"/options", nil, &obj)
	return obj.Fields, err
}
