package cmccloudv2

import (
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func managedMysqlDatabaseSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the MySQL instance. Changing this creates a new database",
		},
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the database. Changing this creates a new database",
		},
		// ForceNew của 2 trường dưới được xử lý trong CustomizeDiff
		"character_set": {
			Type:        schema.TypeString,
			Optional:    true,
			Default:     "utf8mb4",
			Description: "Character set of the database. Default is `utf8mb4`. Changes made outside of Terraform are not detected. Changing this creates a new database, except after an import, when the value is only recorded",
		},
		"collation": {
			Type:        schema.TypeString,
			Optional:    true,
			Default:     "utf8mb4_unicode_ci",
			Description: "Collation of the database, must belong to `character_set`. Default is `utf8mb4_unicode_ci`. Changes made outside of Terraform are not detected. Changing this creates a new database, except after an import, when the value is only recorded",
		},
	}
}
