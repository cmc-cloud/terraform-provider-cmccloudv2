package cmccloudv2

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/helper/validation"
)

func managedPostgresqlConfigTemplateSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"name": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validation.StringMatch(regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.\-]{0,63}$`), "must have at most 64 characters: letters, numbers, spaces, `_`, `.`, `-`, and start with a letter or a number"),
			Description:  "Name of the configuration template, unique in the project",
		},
		"description": {
			Type:         schema.TypeString,
			Optional:     true,
			ValidateFunc: validation.StringLenBetween(0, 255),
			Description:  "Description of the configuration template, maximum 255 characters",
		},
		"configs": {
			Type:        schema.TypeMap,
			Required:    true,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "Settings of the template, at least one is required. Settings that can only be set when an instance is created are allowed here",
		},
		"created_at": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "Created time",
		},
	}
}
