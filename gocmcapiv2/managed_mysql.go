package gocmcapiv2

import (
	"errors"
	"fmt"
	"regexp"
)

// ManagedMysqlService quản lý MySQL Instance (api /mysql) và configuration template (api /db2/configuration/mysql)
type ManagedMysqlService interface {
	ManagedDatabaseService
	Get(id string) (ManagedMysqlInstance, error)
	Restore(sourceId string, params map[string]interface{}) (CreateResponse, error)
	Resize(id string, params map[string]interface{}) error
	ResizeVolume(id string, volumeSize int) error
	UpdateStorageAutoscaling(id string, params map[string]interface{}) error
	UpdateBackupPolicy(id string, params map[string]interface{}) error
	UpdateAccessCidrs(id string, params map[string]interface{}) error

	GetDatabase(id string, name string) (ManagedMysqlDatabase, error)
	CreateDatabase(id string, params map[string]interface{}) error

	GetUser(id string, name string, host string) (ManagedMysqlUser, error)
	CreateUser(id string, params map[string]interface{}) error
	UpdateUser(id string, name string, host string, params map[string]interface{}) error
	DeleteUser(id string, name string, host string) error
}

type ManagedMysqlInstance struct {
	ID                          string    `json:"id"`
	Name                        string    `json:"name"`
	BillingMode                 string    `json:"billing_mode"`
	Version                     string    `json:"version"`
	Mode                        string    `json:"mode"`
	ClusterSize                 FlexInt   `json:"cluster_size"`
	FlavorID                    string    `json:"flavor_id"`
	RAM                         FlexInt   `json:"ram"`
	VolumeType                  string    `json:"volume_type"`
	VolumeSize                  FlexInt   `json:"volume_size"`
	LbSubnetID                  string    `json:"lb_subnet_id"`
	EnableBackup                FlexBool  `json:"enable_backup"`
	BackupCreationCron          string    `json:"backup_creation_cron"`
	RetentionMaxAge             FlexInt   `json:"backup_rentation"`
	EnablePitr                  FlexBool  `json:"enable_pitr"`
	EnableStorageAutoscaling    FlexBool  `json:"enable_storage_autoscaling"`
	StorageAutoscalingThreshold FlexInt   `json:"storage_autoscaling_threshold"`
	StorageAutoscalingIncrement FlexInt   `json:"storage_autoscaling_increment"`
	StorageAutoscalingMax       FlexInt   `json:"storage_autoscaling_max"`
	EnableMtls                  *FlexBool `json:"enable_mtls"` // nil = không rõ, instance tạo trước khi hệ thống lưu thông tin này
	LbSourceCidrs               []string  `json:"lb_source_cidrs"`
	LbDashboardSourceCidrs      []string  `json:"lb_dashboard_source_cidrs"`
	ProxyDomain                 string    `json:"proxy_domain"`
	ProxyIP                     string    `json:"lb_vip"`
	ConfigTemplateID            string    `json:"config_template_id"`
	SupportConfiguration        FlexBool  `json:"support_configuration"`
	Status                      string    `json:"status"`
	Created                     string    `json:"created"`
	Tags                        []Tag     `json:"tags"`
}

type ManagedMysqlDatabase struct {
	Name string `json:"name"`
}

type ManagedMysqlUser struct {
	Name               string                          `json:"name"`
	Host               string                          `json:"host"`
	GlobalPrivileges   []string                        `json:"global_privileges"`
	DatabasePrivileges []ManagedMysqlDatabasePrivilege `json:"database_privileges"`
}

type ManagedMysqlDatabasePrivilege struct {
	Database   string   `json:"database"`
	Privileges []string `json:"privileges"`
}

type managedMysql struct {
	managedDatabase
}

func newManagedMysql(client *Client) *managedMysql {
	return &managedMysql{managedDatabase{client: client, service: "mysql", notFoundRegex: managedMysqlNotFoundRegex}}
}

var managedMysqlNotFoundRegex = regexp.MustCompile("(Instance not found|Invalid cluster id|Invalid user name|Backup not found)")

func (s *managedMysql) Get(id string) (ManagedMysqlInstance, error) {
	var obj ManagedMysqlInstance
	err := s.get(s.instancePath(id), nil, &obj)
	return obj, err
}

func (s *managedMysql) Restore(sourceId string, params map[string]interface{}) (CreateResponse, error) {
	return s.create(s.instancePath(sourceId, "backup", "restore_to_new"), params)
}

func (s *managedMysql) Resize(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformAction(s.instancePath(id, "resize"), params))
}

func (s *managedMysql) ResizeVolume(id string, volumeSize int) error {
	return s.action(s.client.PerformAction(s.instancePath(id, "resize_volume"), map[string]interface{}{"volume_size": volumeSize}))
}

func (s *managedMysql) UpdateStorageAutoscaling(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "storage_autoscaling"), params))
}

func (s *managedMysql) UpdateBackupPolicy(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformUpdate(s.instancePath(id, "backup_policy"), params))
}

func (s *managedMysql) UpdateAccessCidrs(id string, params map[string]interface{}) error {
	return s.action(s.client.PerformAction(s.instancePath(id, "update_access_cidrs"), params))
}

// GetDatabase tìm trong danh sách, vì api chi tiết không phân biệt được "không tồn tại" với tên không hợp lệ
func (s *managedMysql) GetDatabase(id string, name string) (ManagedMysqlDatabase, error) {
	items := make([]ManagedMysqlDatabase, 0)
	if err := s.get(s.instancePath(id, "database"), nil, &items); err != nil {
		return ManagedMysqlDatabase{}, err
	}
	for _, item := range items {
		if item.Name == name {
			return item, nil
		}
	}
	return ManagedMysqlDatabase{}, fmt.Errorf("database `%s` not found: %w", name, ErrNotFound)
}

func (s *managedMysql) CreateDatabase(id string, params map[string]interface{}) error {
	_, err := s.create(s.instancePath(id, "database"), params)
	return err
}

// các api user trả về 404 khi region chưa bật tính năng này, không được hiểu nhầm là user đã bị xóa
func (s *managedMysql) userError(err error) error {
	if errors.Is(err, ErrNotFound) && !s.notFoundRegex.MatchString(err.Error()) {
		return fmt.Errorf("managing users of MySQL instances is not available in this region (%s)", err.Error())
	}
	return err
}

func (s *managedMysql) GetUser(id string, name string, host string) (ManagedMysqlUser, error) {
	var obj ManagedMysqlUser
	err := s.get(s.instancePath(id, "user", name, host), nil, &obj)
	return obj, s.userError(err)
}

func (s *managedMysql) CreateUser(id string, params map[string]interface{}) error {
	return s.userError(s.action(s.client.PerformAction(s.instancePath(id, "user"), params)))
}

func (s *managedMysql) UpdateUser(id string, name string, host string, params map[string]interface{}) error {
	return s.userError(s.action(s.client.PerformUpdate(s.instancePath(id, "user", name, host), params)))
}

func (s *managedMysql) DeleteUser(id string, name string, host string) error {
	return s.userError(s.action(s.client.PerformDelete(s.instancePath(id, "user", name, host))))
}
