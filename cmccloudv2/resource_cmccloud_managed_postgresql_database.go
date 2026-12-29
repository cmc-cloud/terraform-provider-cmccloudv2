package cmccloudv2

import (
	"errors"
	"fmt"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

const managedPostgresqlDatabaseKind = "database"

func resourceManagedPostgresqlDatabase() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a database in a `cmccloudv2_managed_postgresql_instance`",
		Create:      resourceManagedPostgresqlDatabaseCreate,
		Read:        resourceManagedPostgresqlDatabaseRead,
		Update:      resourceManagedPostgresqlDatabaseUpdate,
		Delete:      resourceManagedPostgresqlDatabaseDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(60 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(60 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedPostgresqlDatabaseSchema(),
	}
}

func resourceManagedPostgresqlDatabaseCreate(d *schema.ResourceData, meta interface{}) error {
	instanceId := d.Get("instance_id").(string)
	name := d.Get("name").(string)
	err := withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutCreate), func() error {
		return getClient(meta).ManagedPostgresql.CreateDatabase(instanceId, name, d.Get("owner").(string))
	})
	if err != nil {
		return fmt.Errorf("error creating PostgreSQL database [%s]: %v", name, err)
	}
	d.SetId(buildManagedDatabaseChildID(instanceId, managedPostgresqlDatabaseKind, name))
	return resourceManagedPostgresqlDatabaseRead(d, meta)
}

func resourceManagedPostgresqlDatabaseRead(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedPostgresqlDatabaseKind)
	if err != nil {
		return err
	}
	database, err := getClient(meta).ManagedPostgresql.GetDatabase(instanceId, name)
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL database [%s]: %v", d.Id(), err)
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("name", database.Name)
	_ = d.Set("owner", database.Owner)
	return nil
}

func resourceManagedPostgresqlDatabaseUpdate(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedPostgresqlDatabaseKind)
	if err != nil {
		return err
	}
	if d.HasChange("owner") {
		owner := d.Get("owner").(string)
		client := getClient(meta)
		err := withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutUpdate), func() error {
			// không có api sửa database, đổi owner bằng cách gán quyền owner cho role mới
			if err := client.ManagedPostgresql.SetPrivilege(instanceId, owner, name, "owner"); err != nil {
				return err
			}
			database, err := client.ManagedPostgresql.GetDatabase(instanceId, name)
			if err == nil && database.Owner != owner {
				err = fmt.Errorf("the owner is still `%s` after the change", database.Owner)
			}
			return err
		})
		if err != nil {
			return fmt.Errorf("error changing owner of PostgreSQL database [%s] to `%s`: %v", d.Id(), owner, err)
		}
	}
	return resourceManagedPostgresqlDatabaseRead(d, meta)
}

func resourceManagedPostgresqlDatabaseDelete(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedPostgresqlDatabaseKind)
	if err != nil {
		return err
	}
	client := getClient(meta)
	err = withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutDelete), func() error {
		if err := client.ManagedPostgresql.DeleteDatabase(instanceId, name); err != nil {
			return err
		}
		// api xóa chạy ngầm, trả về trước khi database bị xóa
		_, err := waitUntilResourceDeleted(d, meta, WaitConf{
			Delay:      managedDatabaseWaitDelay / 2,
			MinTimeout: managedDatabaseWaitPoll / 4,
		}, func(id string) (any, error) {
			return client.ManagedPostgresql.GetDatabase(instanceId, name)
		})
		return err
	})
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting PostgreSQL database [%s]: %v", d.Id(), err)
	}
	return nil
}
