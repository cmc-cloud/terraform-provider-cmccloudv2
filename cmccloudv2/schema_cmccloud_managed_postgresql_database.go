package cmccloudv2

import (
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func managedPostgresqlDatabaseSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the PostgreSQL instance. Changing this creates a new database",
		},
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the database. Changing this creates a new database",
		},
		"owner": {
			Type:         schema.TypeString,
			Optional:     true,
			Default:      "admin",
			ValidateFunc: validateName,
			Description:  "Name of the role that owns the database. Default is `admin`",
		},
	}
}
