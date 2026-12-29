package cmccloudv2

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/helper/validation"
)

func managedMysqlUserSchema() map[string]*schema.Schema {
	privilege := &schema.Schema{
		Type:         schema.TypeString,
		ValidateFunc: validation.StringMatch(regexp.MustCompile(`^[A-Z_]+( [A-Z_]+)*$`), "must be a MySQL privilege in uppercase, for example `SELECT`"),
	}
	return map[string]*schema.Schema{
		"instance_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateUUID,
			Description:  "ID of the MySQL instance. Changing this creates a new user",
		},
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validateName,
			Description:  "Name of the user. Changing this creates a new user",
		},
		"host": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			Default:      "%",
			ValidateFunc: validation.StringMatch(regexp.MustCompile(`^(%|localhost|(\d{1,3}\.){3}\d{1,3}|(\d{1,3}\.){1,3}%|%\.[a-zA-Z0-9.-]+)$`), "must be `%`, `localhost`, an IPv4 address, or a pattern such as `192.168.%` or `%.example.com`"),
			Description:  "Host that the user connects from: `%` (any host), `localhost`, an IPv4 address, or a pattern such as `192.168.%` or `%.example.com`. Default is `%`. Changing this creates a new user",
		},
		"password": {
			Type:         schema.TypeString,
			Required:     true,
			Sensitive:    true,
			ValidateFunc: validateManagedMysqlUserPassword,
			Description:  "Password of the user. Minimum length is 12, with at least one uppercase letter, one lowercase letter, one number and one special character of ``!@#%^&*()_+-=[]{}.<>?~``",
		},
		"global_privileges": {
			Type:        schema.TypeSet,
			Optional:    true,
			Elem:        privilege,
			Description: "Global privileges of the user, for example `PROCESS`",
		},
		"database_privilege": {
			Type:        schema.TypeSet,
			Optional:    true,
			Description: "Privileges of the user on a database. Each database can be declared only once. Privileges that are not declared here are removed from the user",
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"database": {
						Type:         schema.TypeString,
						Required:     true,
						ValidateFunc: validateName,
						Description:  "Name of the database",
					},
					"privileges": {
						Type:        schema.TypeSet,
						Required:    true,
						MinItems:    1,
						Elem:        privilege,
						Description: "Privileges on the database, for example `SELECT`, `INSERT`, `SHOW VIEW`",
					},
				},
			},
		},
	}
}
