package cmccloudv2

import (
	"errors"
	"fmt"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func resourceManagedPostgresqlConfigTemplate() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a configuration template, whose settings are copied to a `cmccloudv2_managed_postgresql_instance` when it is created. Updating the template does not change existing instances",
		Create:      resourceManagedPostgresqlConfigTemplateCreate,
		Read:        resourceManagedPostgresqlConfigTemplateRead,
		Update:      resourceManagedPostgresqlConfigTemplateUpdate,
		Delete:      resourceManagedPostgresqlConfigTemplateDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		SchemaVersion: 1,
		Schema:        managedPostgresqlConfigTemplateSchema(),
	}
}

func getManagedPostgresqlConfigTemplateParams(d *schema.ResourceData) map[string]interface{} {
	return map[string]interface{}{
		"name":        d.Get("name").(string),
		"description": d.Get("description").(string),
		"config":      d.Get("configs").(map[string]interface{}),
	}
}

func resourceManagedPostgresqlConfigTemplateCreate(d *schema.ResourceData, meta interface{}) error {
	template, err := getClient(meta).ManagedPostgresql.CreateConfigTemplate(getManagedPostgresqlConfigTemplateParams(d))
	if err != nil {
		return fmt.Errorf("error creating PostgreSQL configuration template: %v", err)
	}
	d.SetId(template.ID)
	return resourceManagedPostgresqlConfigTemplateRead(d, meta)
}

func resourceManagedPostgresqlConfigTemplateRead(d *schema.ResourceData, meta interface{}) error {
	template, err := getClient(meta).ManagedPostgresql.GetConfigTemplate(d.Id())
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL configuration template [%s]: %v", d.Id(), err)
	}
	_ = d.Set("name", template.Name)
	_ = d.Set("description", template.Description)
	_ = d.Set("configs", flattenManagedPostgresqlConfigs(template.Config))
	_ = d.Set("created_at", template.CreatedAt)
	return nil
}

func flattenManagedPostgresqlConfigs(config map[string]gocmcapiv2.FlexString) map[string]interface{} {
	configs := map[string]interface{}{}
	for name, value := range config {
		configs[name] = string(value)
	}
	return configs
}

func resourceManagedPostgresqlConfigTemplateUpdate(d *schema.ResourceData, meta interface{}) error {
	// api thay thế toàn bộ config cũ bằng config mới
	if err := getClient(meta).ManagedPostgresql.UpdateConfigTemplate(d.Id(), getManagedPostgresqlConfigTemplateParams(d)); err != nil {
		return fmt.Errorf("error updating PostgreSQL configuration template [%s]: %v", d.Id(), err)
	}
	return resourceManagedPostgresqlConfigTemplateRead(d, meta)
}

func resourceManagedPostgresqlConfigTemplateDelete(d *schema.ResourceData, meta interface{}) error {
	err := getClient(meta).ManagedPostgresql.DeleteConfigTemplate(d.Id())
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting PostgreSQL configuration template [%s]: %v", d.Id(), err)
	}
	return nil
}
