package cmccloudv2

import (
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/helper/validation"
)

func managedPostgresqlRoleSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the PostgreSQL instance. Changing this creates a new role",
		},
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the role. Changing this creates a new role",
		},
		"password": {
			Type:         schema.TypeString,
			Optional:     true,
			Sensitive:    true,
			ValidateFunc: validateManagedPostgresqlRolePassword,
			Description:  "Password of the role: 8 to 32 letters and numbers, with at least one uppercase letter, one lowercase letter and one number. Removing it keeps the current password",
		},
		"can_login": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			Description: "Whether the role can log in. Default is `true`",
		},
		"inherit": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     true,
			Description: "Whether the role inherits the privileges of the roles it is a member of. Default is `true`",
		},
		"create_role": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether the role can create other roles. Default is `false`",
		},
		"create_db": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether the role can create databases. Default is `false`",
		},
		"bypass_rls": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether the role bypasses row-level security policies. Default is `false`",
		},
		"replication": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Whether the role can initiate streaming replication. Default is `false`",
		},
		"connection_limit": {
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      -1,
			ValidateFunc: validation.IntBetween(-1, 5000),
			Description:  "Maximum number of concurrent connections of the role, `-1` for unlimited. Default is `-1`",
		},
		"member_of": {
			Type:        schema.TypeSet,
			Optional:    true,
			Elem:        &schema.Schema{Type: schema.TypeString, ValidateFunc: validateName},
			Description: "Names of the roles that this role is a member of. Besides your own roles, these system roles are allowed: `pg_monitor`, `pg_signal_backend`, `pg_read_all_settings`, `pg_read_all_stats`, `pg_read_all_data`, `pg_write_all_data`",
		},
	}
}
