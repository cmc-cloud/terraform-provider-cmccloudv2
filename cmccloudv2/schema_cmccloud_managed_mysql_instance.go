package cmccloudv2

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/helper/validation"
)

// khoảng giá trị của các trường dung lượng do backend kiểm tra
func managedMysqlInstanceSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.StringMatch(regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,15}[a-z0-9])?$`), "only lowercase letters, numbers and '-' are allowed, must start and end with a letter or number, maximum length is 17"),
			Description:  "Name of the MySQL instance. Only lowercase letters, numbers and `-`, maximum 17 characters. Changing this creates a new instance",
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
			Description: "Full version of MySQL, for example `8.0.46-38.1`. An unsupported version is rejected in the plan with the list of available versions. Changing this creates a new instance",
		},
		"mode": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			Default:      "single",
			ValidateFunc: validation.StringInSlice([]string{"single", "master-slave", "cluster"}, false),
			Description:  "Deployment mode: `single`, `master-slave` or `cluster`. Default is `single`. Changing this creates a new instance",
		},
		"cluster_size": {
			Type:         schema.TypeInt,
			Optional:     true,
			ValidateFunc: validation.IntInSlice([]int{3, 5}),
			Description:  "Number of nodes: `3` or `5`. Required when `mode` is `cluster`, not allowed in other modes. It can not be decreased",
		},
		"flavor_id": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the flavor, see data source `cmccloudv2_managed_mysql_flavor`",
		},
		"volume_type": {
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
			Description: "Type of the data volume. Changing this creates a new instance",
		},
		"volume_size": {
			Type:             schema.TypeInt,
			Required:         true,
			DiffSuppressFunc: suppressManagedDatabaseAutoscaledSize("enable_storage_autoscaling"),
			Description:      "Size of the data volume in GB. It can not be decreased. When `enable_storage_autoscaling` is `true`, a volume that has grown above this value is not reported as a change",
		},
		"lb_subnet_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the subnet for the endpoint of the instance. Changing this creates a new instance",
		},
		"proxy_domain": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			ValidateFunc: validateDomainName,
			Description:  "Domain name of the endpoint. Default is `<name>.internal`. It can not be set together with `restore`. Changing this creates a new instance",
		},
		"enable_mtls": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether to enable mTLS for client connections. Default is `false`. It can not be changed after the instance is created",
		},
		"lb_source_cidrs": {
			Type:        schema.TypeSet,
			Optional:    true,
			Elem:        &schema.Schema{Type: schema.TypeString, ValidateFunc: validateIPCidrRange},
			Description: "CIDRs that are allowed to access the instance. Removing it clears the list on the instance",
		},
		"lb_dashboard_source_cidrs": {
			Type:        schema.TypeSet,
			Optional:    true,
			Elem:        &schema.Schema{Type: schema.TypeString, ValidateFunc: validateIPCidrRange},
			Description: "CIDRs that are allowed to access the dashboard of the instance. Removing it clears the list on the instance",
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
			ValidateFunc: validation.IntBetween(70, 100),
			Description:  "Used percentage of the data volume that triggers autoscaling, from 70 to 100. Default is `70`",
		},
		"storage_autoscaling_increment": {
			Type:        schema.TypeInt,
			Optional:    true,
			Default:     10,
			Description: "Number of GB added to the data volume each time. Default is `10`",
		},
		"storage_autoscaling_max": {
			Type:        schema.TypeInt,
			Optional:    true,
			Default:     5000,
			Description: "Maximum size of the data volume in GB, must not be less than `volume_size`. Default is `5000`",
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
			ValidateFunc: validation.IntBetween(1, 60),
			Description:  "Number of days to keep backups, from 1 to 60. Default is `14`",
		},
		"enable_pitr": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether to enable point-in-time recovery, requires `enable_backup`. Default is `false`",
		},
		"config_template_id": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the configuration template to copy settings from when the instance is created. Later changes of the template do not affect the instance. It can not be set together with `restore`. Changing this creates a new instance, use `configs` to change the settings of a running instance",
		},
		"configs": {
			Type:        schema.TypeMap,
			Optional:    true,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "Settings to apply on the running instance. Only the settings listed here are managed; removing one keeps its current value on the instance. Settings that can only be set at creation must be set in a configuration template",
		},
		"allow_config_restart": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether changes of `configs` are allowed to restart the nodes of an existing instance one by one. When `false`, a change that needs a restart is rejected in the plan. Default is `false`",
		},
		"restore": {
			Type:        schema.TypeList,
			Optional:    true,
			MaxItems:    1,
			Description: "Create the instance from a backup of another instance. Arguments that can not be updated must have the same values as the source instance. Only used when the instance is created, it can be removed later",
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
						Required:     true,
						ValidateFunc: validateName,
						Description:  "Name of the backup",
					},
					"pitr_time": {
						Type:         schema.TypeString,
						Optional:     true,
						ValidateFunc: validation.StringMatch(regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}[+-]\d{2}:\d{2}$`), "must have the format `YYYY-MM-DD hh:mm:ss+07:00`"),
						Description:  "Point in time to restore, within the recovery window of the backup, for example `2026-07-01 20:00:00+07:00`. If not set, the data is restored to the time of the backup",
					},
				},
			},
		},
		"tags": tagSchema(),
		"proxy_ip": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "IP address of the endpoint",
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
