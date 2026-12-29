package cmccloudv2

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func datasourceManagedDatabaseConfigTemplate(engine managedDatabaseEngine) *schema.Resource {
	return &schema.Resource{
		Description: fmt.Sprintf("Gets a configuration template for `%s_instance`", engine.prefix),
		Read:        engine.crud(datasourceManagedDatabaseConfigTemplateRead),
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

func datasourceManagedDatabaseConfigTemplateRead(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	service := engine.service(meta)
	id := d.Get("config_template_id").(string)
	if id == "" {
		name := d.Get("name").(string)
		templates, err := service.ListConfigTemplates(name)
		if err != nil {
			return fmt.Errorf("error when get %s configuration templates: %v", engine.label, err)
		}
		ids := []string{}
		for _, template := range templates { // api lọc theo kiểu "chứa"
			if template.Name == name {
				ids = append(ids, template.ID)
			}
		}
		if err := checkManagedDatabaseSingleResult(len(ids)); err != nil {
			return err
		}
		id = ids[0]
	}
	// api danh sách không trả về config
	template, err := service.GetConfigTemplate(id)
	if err != nil {
		return fmt.Errorf("error retrieving %s configuration template [%s]: %v", engine.label, id, err)
	}
	d.SetId(template.ID)
	_ = d.Set("config_template_id", template.ID)
	_ = d.Set("name", template.Name)
	_ = d.Set("description", template.Description)
	_ = d.Set("configs", flattenManagedDatabaseConfigs(template.Config))
	_ = d.Set("created_at", template.CreatedAt)
	return nil
}
