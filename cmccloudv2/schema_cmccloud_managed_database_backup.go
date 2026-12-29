package cmccloudv2

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func managedDatabaseBackupSchema(engine managedDatabaseEngine) map[string]*schema.Schema {
	fields := map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  fmt.Sprintf("ID of the %s instance. Changing this creates a new backup", engine.label),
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
	}
	for name, description := range engine.backupFields {
		fields[name] = &schema.Schema{
			Type:        schema.TypeString,
			Computed:    true,
			Description: description,
		}
	}
	return fields
}
