package cmccloudv2

import (
	"regexp"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/helper/validation"
)

func managedPostgresqlInstanceSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.StringMatch(regexp.MustCompile(`^[a-z]([-a-z0-9]{0,56}[a-z0-9])?$`), "only lowercase letters, numbers and '-' are allowed, must start with a letter, end with a letter or number, maximum length is 58"),
			Description:  "Name of the PostgreSQL instance. Only lowercase letters, numbers and `-`, maximum 58 characters. Changing this creates a new instance",
		},
		"billing_mode": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validateBillingMode,
			Description:  "The billing mode of the instance: `monthly` or `hourly`. It can not be changed after the instance is created",
		},
		"version": {
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
			Description: "Full version of PostgreSQL, for example `17.12`. An unsupported version is rejected in the plan with the list of available versions. Changing this creates a new instance",
		},
		"deployment_model": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			Default:      "standalone",
			ValidateFunc: validation.StringInSlice([]string{"standalone", "master-slave", "cluster"}, false),
			Description:  "Deployment model: `standalone`, `master-slave` or `cluster`. Default is `standalone`. Changing this creates a new instance",
		},
		"flavor_id": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the flavor, see data source `cmccloudv2_managed_postgresql_flavor`",
		},
		"admin_password": {
			Type:         schema.TypeString,
			Optional:     true,
			Sensitive:    true,
			ValidateFunc: validateManagedPostgresqlAdminPassword,
			Description:  "Password of the `admin` role. Required unless `restore` is set (a restored instance keeps the password of the source instance). Minimum length is 12, with at least one uppercase letter, one lowercase letter, one number and one special character. It can not be changed after the instance is created",
		},
		"lb_subnet_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the subnet for the endpoints of the instance. Changing this creates a new instance",
		},
		"enable_lb_internal": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     true,
			Description: "Whether the endpoints of the instance are internal only. Default is `true`. Changing this creates a new instance",
		},
		"volume_size": {
			Type:             schema.TypeInt,
			Required:         true,
			ValidateFunc:     validateIntStep(20, 2000, 10),
			DiffSuppressFunc: suppressManagedPostgresqlAutoscaledSize("enable_storage_autoscaling"),
			Description:      "Size of the data volume in GB, from 20 to 2000, a multiple of 10. It can not be decreased. When `enable_storage_autoscaling` is `true`, a volume that has grown above this value is not reported as a change",
		},
		"wal_storage_size": {
			Type:             schema.TypeInt,
			Optional:         true,
			Default:          10,
			ValidateFunc:     validateIntStep(10, 1000, 10),
			DiffSuppressFunc: suppressManagedPostgresqlAutoscaledSize("enable_wal_storage_autoscaling"),
			Description:      "Size of the WAL volume in GB, from 10 to 1000, a multiple of 10. Default is `10`. It can not be decreased. When `enable_wal_storage_autoscaling` is `true`, a volume that has grown above this value is not reported as a change",
		},
		"enable_storage_autoscaling": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			Description: "Whether to increase the data volume automatically. Default is `true`",
		},
		"storage_autoscaling_threshold": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      70,
			ValidateFunc: validation.IntBetween(70, 90),
			Description:  "Used percentage of the data volume that triggers autoscaling, from 70 to 90. Default is `70`",
		},
		"storage_autoscaling_increment": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      10,
			ValidateFunc: validateIntStep(10, 1000, 10),
			Description:  "Number of GB added to the data volume each time, from 10 to 1000, a multiple of 10. Default is `10`",
		},
		"storage_autoscaling_max": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      2000,
			ValidateFunc: validation.IntBetween(10, 2000),
			Description:  "Maximum size of the data volume in GB, must not be less than `volume_size`. Default is `2000`",
		},
		"enable_wal_storage_autoscaling": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			Description: "Whether to increase the WAL volume automatically. Default is `true`",
		},
		"wal_storage_autoscaling_threshold": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      70,
			ValidateFunc: validation.IntBetween(70, 90),
			Description:  "Used percentage of the WAL volume that triggers autoscaling, from 70 to 90. Default is `70`",
		},
		"wal_storage_autoscaling_increment": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      10,
			ValidateFunc: validateIntStep(10, 50, 10),
			Description:  "Number of GB added to the WAL volume each time, from 10 to 50, a multiple of 10. Default is `10`",
		},
		"wal_storage_autoscaling_max": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      1000,
			ValidateFunc: validation.IntBetween(10, 1000),
			Description:  "Maximum size of the WAL volume in GB, must not be less than `wal_storage_size`. Default is `1000`",
		},
		"enable_backup": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			Description: "Whether to back up the instance on a schedule. Default is `true`",
		},
		"backup_creation_cron": {
			Type:         schema.TypeString,
			Optional:     true,
			Default:      "0 2 * * *",
			ValidateFunc: validation.StringMatch(regexp.MustCompile(`^\S+( \S+){4}$`), "must be a cron expression with 5 fields separated by a single space"),
			Description:  "Cron expression (5 fields) of the backup schedule. Default is `0 2 * * *`",
		},
		"retention_max_age": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      14,
			ValidateFunc: validation.IntBetween(7, 60),
			Description:  "Number of days to keep backups, from 7 to 60. Default is `14`",
		},
		"enable_pitr": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     true,
			Description: "Whether to enable point-in-time recovery. Default is `true`. Changing this creates a new instance",
		},
		"enable_timescale": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     false,
			Description: "Whether to enable TimescaleDB. Default is `false`. Changing this creates a new instance",
		},
		"enable_audit": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     false,
			Description: "Whether to enable audit logging. Default is `false`. Changing this creates a new instance",
		},
		"enable_log_connections": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     false,
			Description: "Whether to log connections. Default is `false`. Changing this creates a new instance",
		},
		"enable_log_disconnections": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     false,
			Description: "Whether to log disconnections. Default is `false`. Changing this creates a new instance",
		},
		"mtls": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			Default:      "none",
			ValidateFunc: validation.StringInSlice([]string{"none", "tls", "mtls"}, false),
			Description:  "Encryption of client connections: `none`, `tls` or `mtls`. Default is `none`. Changing this creates a new instance",
		},
		"storage_encryption": {
			Type:        schema.TypeBool,
			Optional:    true,
			ForceNew:    true,
			Default:     false,
			Description: "Whether to encrypt the volumes. Default is `false`. Changing this creates a new instance",
		},
		"readwrite_domain": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			ValidateFunc: validateDomainName,
			Description:  "Domain name of the read-write endpoint. Default is `<name>-rw.internal`. Changing this creates a new instance",
		},
		"readonly_domain": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			ValidateFunc: validateDomainName,
			Description:  "Domain name of the read-only endpoint. Default is `<name>-ro.internal`. Changing this creates a new instance",
		},
		"statement_timeout": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      60000,
			ValidateFunc: validateZeroOrIntStep(1000, 300000, 1000),
			Description:  "Maximum duration of a statement in milliseconds: `0` (unlimited) or a multiple of 1000 from 1000 to 300000. Default is `60000`",
		},
		"lock_timeout": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      0,
			ValidateFunc: validateZeroOrIntStep(1000, 30000, 1000),
			Description:  "Maximum time to wait for a lock in milliseconds: `0` (unlimited) or a multiple of 1000 from 1000 to 30000. Default is `0`",
		},
		"idle_in_transaction_session_timeout": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      0,
			ValidateFunc: validateZeroOrIntStep(10000, 3600000, 1000),
			Description:  "Maximum idle time inside a transaction in milliseconds: `0` (unlimited) or a multiple of 1000 from 10000 to 3600000. Default is `0`",
		},
		"log_min_duration_statement": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      20000,
			ValidateFunc: validation.IntBetween(-1, 60000),
			Description:  "Statements that run at least this number of milliseconds are logged, `-1` to disable. Default is `20000`",
		},
		"work_mem": {
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntBetween(4, 128),
			Description:  "Memory for each query operation in MB, from 4 to 128 and not more than 25% of RAM divided by `max_connections`. If not set, the service chooses a value",
		},
		"maintenance_work_mem": {
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntBetween(64, 2048),
			Description:  "Memory for maintenance operations in MB, from 64 to 2048 and not more than 5% of RAM. If not set, the service chooses a value",
		},
		"max_connections": {
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntBetween(100, 5000),
			Description:  "Maximum number of connections, from 100 to 5000. If not set, the service chooses a value. Changing this may restart the instance, see `allow_config_restart`",
		},
		"config_template_id": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the configuration template to copy settings from when the instance is created. Later changes of the template do not affect the instance. Changing this creates a new instance, use `configs` to change the settings of a running instance",
		},
		"configs": {
			Type:        schema.TypeMap,
			Optional:    true,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "Settings to apply on the running instance. Only the settings listed here are managed; removing one keeps its current value on the instance. Settings that can only be set at creation must be set in a configuration template. Settings that have their own argument, such as `max_connections` or `work_mem`, are not allowed here",
		},
		"allow_config_restart": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether changes of `configs` and `max_connections` are allowed to restart the nodes of an existing instance one by one. When `false`, a change that needs a restart is rejected in the plan. Default is `false`",
		},
		"restore": {
			Type:        schema.TypeList,
			Optional:    true,
			MaxItems:    1,
			Description: "Create the instance from a backup, or from a point in time, of another instance. Arguments that can not be updated must have the same values as the source instance. Only used when the instance is created, it can be removed later",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"source_instance_id": {
						Type:         schema.TypeString,
						Required:     true,
						ValidateFunc: validateUUID,
						Description:  "ID of the instance to restore from",
					},
					"backup_name": {
						Type:         schema.TypeString,
						Optional:     true,
						ValidateFunc: validateName,
						Description:  "Name of the backup. Exactly one of `backup_name` and `pitr_time` must be set",
					},
					"pitr_time": {
						Type:         schema.TypeString,
						Optional:     true,
						ValidateFunc: validation.StringMatch(regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}$`), "must have the format `YYYY-MM-DD hh:mm:ss+07:00`"),
						Description:  "Point in time to restore, for example `2026-07-01 20:00:00+07:00`. Exactly one of `backup_name` and `pitr_time` must be set",
					},
				},
			},
		},
		"tags": tagSchema(),
		"readwrite_ip": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "IP address of the read-write endpoint",
		},
		"readonly_ip": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "IP address of the read-only endpoint",
		},
		"status": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Status of the instance",
		},
		"created_at": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Created time",
		},
	}
}

// ổ đĩa đã được autoscaling tăng lên lớn hơn giá trị trong .tf => không coi là thay đổi
func suppressManagedPostgresqlAutoscaledSize(enableKey string) schema.SchemaDiffSuppressFunc {
	return func(k, old, new string, d *schema.ResourceData) bool {
		oldSize, err1 := strconv.Atoi(old)
		newSize, err2 := strconv.Atoi(new)
		return err1 == nil && err2 == nil && d.Id() != "" && oldSize > newSize && d.Get(enableKey).(bool)
	}
}
