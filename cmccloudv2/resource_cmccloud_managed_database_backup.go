package cmccloudv2

import (
	"errors"
	"fmt"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

const managedPostgresqlBackupKind = "backup"

func resourceManagedPostgresqlBackup() *schema.Resource {
	return &schema.Resource{
		Description: "Creates a manual backup of a `cmccloudv2_managed_postgresql_instance`",
		Create:      resourceManagedPostgresqlBackupCreate,
		Read:        resourceManagedPostgresqlBackupRead,
		Delete:      resourceManagedPostgresqlBackupDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(120 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedPostgresqlBackupSchema(),
	}
}

func resourceManagedPostgresqlBackupCreate(d *schema.ResourceData, meta interface{}) error {
	instanceId := d.Get("instance_id").(string)
	name := d.Get("name").(string)
	timeout := d.Timeout(schema.TimeoutCreate)
	err := withManagedPostgresqlInstance(d, meta, instanceId, timeout, func() error {
		if _, err := getClient(meta).ManagedPostgresql.CreateBackup(instanceId, name); err != nil {
			return err
		}
		d.SetId(buildManagedPostgresqlChildID(instanceId, managedPostgresqlBackupKind, name))
		return waitUntilManagedPostgresqlJobFinished(d, meta, instanceId, timeout)
	})
	if err != nil {
		return fmt.Errorf("error creating PostgreSQL backup [%s]: %v", name, err)
	}
	return resourceManagedPostgresqlBackupRead(d, meta)
}

func resourceManagedPostgresqlBackupRead(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedPostgresqlChildID(d.Id(), managedPostgresqlBackupKind)
	if err != nil {
		return err
	}
	backup, err := getClient(meta).ManagedPostgresql.GetBackup(instanceId, name)
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL backup [%s]: %v", d.Id(), err)
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("name", backup.Name)
	_ = d.Set("status", backup.Status)
	_ = d.Set("start_time", backup.StartTime)
	_ = d.Set("end_time", backup.EndTime)
	return nil
}

func resourceManagedPostgresqlBackupDelete(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedPostgresqlChildID(d.Id(), managedPostgresqlBackupKind)
	if err != nil {
		return err
	}
	client := getClient(meta)
	defer lockManagedPostgresqlInstance(instanceId)()
	if err = client.ManagedPostgresql.DeleteBackup(instanceId, name); err == nil {
		_, err = waitUntilResourceDeleted(d, meta, WaitConf{
			Delay:      managedPostgresqlWaitDelay,
			MinTimeout: managedPostgresqlWaitPoll,
		}, func(id string) (any, error) {
			return client.ManagedPostgresql.GetBackup(instanceId, name)
		})
	}
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting PostgreSQL backup [%s]: %v", d.Id(), err)
	}
	return nil
}
