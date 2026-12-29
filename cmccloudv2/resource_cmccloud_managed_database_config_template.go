package cmccloudv2

import (
	"errors"
	"fmt"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func resourceManagedDatabaseConfigTemplate(engine managedDatabaseEngine) *schema.Resource {
	return &schema.Resource{
		Description: fmt.Sprintf("Manages a configuration template, whose settings are copied to a `%s_instance` when it is created. Updating the template does not change existing instances", engine.prefix),
		Create:      engine.crud(resourceManagedDatabaseConfigTemplateCreate),
		Read:        engine.crud(resourceManagedDatabaseConfigTemplateRead),
		Update:      engine.crud(resourceManagedDatabaseConfigTemplateUpdate),
		Delete:      engine.crud(resourceManagedDatabaseConfigTemplateDelete),
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		SchemaVersion: 1,
		Schema:        managedDatabaseConfigTemplateSchema(),
	}
}

func getManagedDatabaseConfigTemplateParams(d *schema.ResourceData) map[string]interface{} {
	return map[string]interface{}{
		"name":        d.Get("name").(string),
		"description": d.Get("description").(string),
		"config":      d.Get("configs").(map[string]interface{}),
	}
}

func resourceManagedDatabaseConfigTemplateCreate(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	template, err := engine.service(meta).CreateConfigTemplate(getManagedDatabaseConfigTemplateParams(d))
	if err != nil {
		return fmt.Errorf("error creating %s configuration template: %v", engine.label, err)
	}
	d.SetId(template.ID)
	return resourceManagedDatabaseConfigTemplateRead(engine, d, meta)
}

func resourceManagedDatabaseConfigTemplateRead(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	template, err := engine.service(meta).GetConfigTemplate(d.Id())
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving %s configuration template [%s]: %v", engine.label, d.Id(), err)
	}
	_ = d.Set("name", template.Name)
	_ = d.Set("description", template.Description)
	_ = d.Set("configs", flattenManagedDatabaseConfigs(template.Config))
	_ = d.Set("created_at", template.CreatedAt)
	return nil
}

func flattenManagedDatabaseConfigs(config map[string]gocmcapiv2.FlexString) map[string]interface{} {
	configs := map[string]interface{}{}
	for name, value := range config {
		configs[name] = string(value)
	}
	return configs
}

func resourceManagedDatabaseConfigTemplateUpdate(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	// api thay thế toàn bộ config cũ bằng config mới
	if err := engine.service(meta).UpdateConfigTemplate(d.Id(), getManagedDatabaseConfigTemplateParams(d)); err != nil {
		return fmt.Errorf("error updating %s configuration template [%s]: %v", engine.label, d.Id(), err)
	}
	return resourceManagedDatabaseConfigTemplateRead(engine, d, meta)
}

func resourceManagedDatabaseConfigTemplateDelete(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	err := engine.service(meta).DeleteConfigTemplate(d.Id())
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting %s configuration template [%s]: %v", engine.label, d.Id(), err)
	}
	return nil
}
