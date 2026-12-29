package gocmcapiv2

import (
	"regexp"
)

// ManagedPostgresqlService quản lý PostgreSQL Instance (api /postgresql) và configuration template (api /db2/configuration/postgresql)
type ManagedPostgresqlService interface {
	ManagedDatabaseService
	Get(id string) (ManagedPostgresqlInstance, error)
	Restore(sourceId string, params map[string]interface{}) (CreateResponse, error)
	Resize(id string, flavorId string) error
	ResizeVolume(id string, volumeSize int, walStorageSize int) error
	UpdateStorageAutoscaling(id string, params map[string]interface{}) error
	UpdateBackupPolicy(id string, params map[string]interface{}) error
	UpdateSettings(id string, params map[string]interface{}) error

	GetDatabase(id string, name string) (ManagedPostgresqlDatabase, error)
	CreateDatabase(id string, name string, owner string) error

	GetRole(id string, name string) (ManagedPostgresqlRole, error)
	CreateRole(id string, params map[string]interface{}) error
	UpdateRole(id string, name string, params map[string]interface{}) error
	DeleteRole(id string, name string) error
	GetPrivilege(id string, role string, database string) (string, error)
	SetPrivilege(id string, role string, database string, privilege string) error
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

// IsBootstrap cho biết config chỉ đặt được khi tạo instance
func (f ManagedDatabaseConfigField) IsBootstrap() bool {
	return bool(f.Bootstrap) || bool(f.BootstrapOnly) || f.ApplyMode == "bootstrap"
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

type managedPostgresql struct {
	managedDatabase
}

func newManagedPostgresql(client *Client) *managedPostgresql {
	return &managedPostgresql{managedDatabase{client: client, service: "postgresql", notFoundRegex: managedPostgresqlNotFoundRegex}}
}

var managedPostgresqlNotFoundRegex = regexp.MustCompile("(Instance not found|Invalid cluster id|(Database|Role) `[^`]*` not found)")

func (s *managedPostgresql) Get(id string) (ManagedPostgresqlInstance, error) {
	var obj ManagedPostgresqlInstance
	err := s.get(s.instancePath(id), nil, &obj)
	return obj, err
}

func (s *managedPostgresql) Restore(sourceId string, params map[string]interface{}) (CreateResponse, error) {
	return s.create(s.instancePath(sourceId, "backup", "restore"), params)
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

func (s *managedPostgresql) GetDatabase(id string, name string) (ManagedPostgresqlDatabase, error) {
	var obj ManagedPostgresqlDatabase
	err := s.get(s.instancePath(id, "database", name), nil, &obj)
	return obj, err
}

func (s *managedPostgresql) CreateDatabase(id string, name string, owner string) error {
	_, err := s.create(s.instancePath(id, "database"), map[string]interface{}{"name": name, "owner": owner})
	return err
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
