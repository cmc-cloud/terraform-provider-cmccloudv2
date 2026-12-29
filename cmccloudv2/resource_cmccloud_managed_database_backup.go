package cmccloudv2

import (
	"errors"
	"fmt"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

const managedDatabaseBackupKind = "backup"

func resourceManagedDatabaseBackup(engine managedDatabaseEngine) *schema.Resource {
	return &schema.Resource{
		Description: fmt.Sprintf("Creates a manual backup of a `%s_instance`", engine.prefix),
		Create:      engine.crud(resourceManagedDatabaseBackupCreate),
		Read:        engine.crud(resourceManagedDatabaseBackupRead),
		Delete:      engine.crud(resourceManagedDatabaseBackupDelete),
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(120 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedDatabaseBackupSchema(engine),
	}
}

func resourceManagedDatabaseBackupCreate(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	instanceId := d.Get("instance_id").(string)
	name := d.Get("name").(string)
	timeout := d.Timeout(schema.TimeoutCreate)
	err := withManagedDatabaseInstance(engine, d, meta, instanceId, timeout, func() error {
		if _, err := engine.service(meta).CreateBackup(instanceId, name); err != nil {
			return err
		}
		d.SetId(buildManagedDatabaseChildID(instanceId, managedDatabaseBackupKind, name))
		return waitUntilManagedDatabaseJobFinished(engine, d, meta, instanceId, timeout)
	})
	if err != nil {
		return fmt.Errorf("error creating %s backup [%s]: %v", engine.label, name, err)
	}
	return resourceManagedDatabaseBackupRead(engine, d, meta)
}

func resourceManagedDatabaseBackupRead(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedDatabaseBackupKind)
	if err != nil {
		return err
	}
	backup, err := engine.service(meta).GetBackup(instanceId, name)
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving %s backup [%s]: %v", engine.label, d.Id(), err)
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("name", backup.Name)
	_ = d.Set("status", backup.Status)
	values := map[string]string{"start_time": backup.StartTime, "end_time": backup.EndTime, "created_at": backup.Created}
	for name := range engine.backupFields {
		_ = d.Set(name, values[name])
	}
	return nil
}

func resourceManagedDatabaseBackupDelete(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedDatabaseBackupKind)
	if err != nil {
		return err
	}
	service := engine.service(meta)
	defer lockManagedDatabaseInstance(instanceId)()
	if err = service.DeleteBackup(instanceId, name); err == nil {
		_, err = waitUntilResourceDeleted(d, meta, WaitConf{
			Delay:      managedDatabaseWaitDelay,
			MinTimeout: managedDatabaseWaitPoll,
		}, func(id string) (any, error) {
			return service.GetBackup(instanceId, name)
		})
	}
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting %s backup [%s]: %v", engine.label, d.Id(), err)
	}
	return nil
}
