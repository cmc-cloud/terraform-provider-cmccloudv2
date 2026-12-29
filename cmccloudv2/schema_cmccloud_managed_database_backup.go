package cmccloudv2

import (
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func managedPostgresqlBackupSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the PostgreSQL instance. Changing this creates a new backup",
		},
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the backup. Changing this creates a new backup",
		},
		"status": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Status of the backup",
		},
		"start_time": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Time when the backup started",
		},
		"end_time": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Time when the backup finished",
		},
	}
}
