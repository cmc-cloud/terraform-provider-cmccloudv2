package cmccloudv2

import (
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/helper/validation"
)

func managedPostgresqlRolePrivilegeSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the PostgreSQL instance",
		},
		"role": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the role",
		},
		"database": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the database",
		},
		"privilege": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validation.StringInSlice([]string{"readwrite", "readonly"}, false),
			Description:  "Privilege of the role on the database: `readwrite` or `readonly`. To make the role the owner of the database, use argument `owner` of `cmccloudv2_managed_postgresql_database`",
		},
	}
}
