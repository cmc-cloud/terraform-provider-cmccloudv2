package cmccloudv2

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func datasourceManagedPostgresqlConfigTemplate() *schema.Resource {
	return &schema.Resource{
		Description: "Gets a configuration template for `cmccloudv2_managed_postgresql_instance`",
		Read:        datasourceManagedPostgresqlConfigTemplateRead,
		Schema: map[string]*schema.Schema{
			"config_template_id": {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{"config_template_id", "name"},
				Description:  "ID of the configuration template. Exactly one of `config_template_id` and `name` must be set",
			},
			"name": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ExactlyOneOf: []string{"config_template_id", "name"},
				Description:  "Name of the configuration template, match exactly",
			},
			"description": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Description of the configuration template",
			},
			"configs": {
				Type:        schema.TypeMap,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Settings of the configuration template",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Created time",
			},
		},
	}
}

func datasourceManagedPostgresqlConfigTemplateRead(d *schema.ResourceData, meta interface{}) error {
	client := getClient(meta)
	id := d.Get("config_template_id").(string)
	if id == "" {
		name := d.Get("name").(string)
		templates, err := client.ManagedPostgresql.ListConfigTemplates(name)
		if err != nil {
			return fmt.Errorf("error when get PostgreSQL configuration templates: %v", err)
		}
		ids := []string{}
		for _, template := range templates { // api lọc theo kiểu "chứa"
			if template.Name == name {
				ids = append(ids, template.ID)
			}
		}
		if err := checkManagedPostgresqlSingleResult(len(ids)); err != nil {
			return err
		}
		id = ids[0]
	}
	// api danh sách không trả về config
	template, err := client.ManagedPostgresql.GetConfigTemplate(id)
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL configuration template [%s]: %v", id, err)
	}
	d.SetId(template.ID)
	_ = d.Set("config_template_id", template.ID)
	_ = d.Set("name", template.Name)
	_ = d.Set("description", template.Description)
	_ = d.Set("configs", flattenManagedPostgresqlConfigs(template.Config))
	_ = d.Set("created_at", template.CreatedAt)
	return nil
}
