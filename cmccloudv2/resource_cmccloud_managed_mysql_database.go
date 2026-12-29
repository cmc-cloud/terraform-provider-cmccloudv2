package cmccloudv2

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

const managedMysqlDatabaseKind = "database"

func resourceManagedMysqlDatabase() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a database in a `cmccloudv2_managed_mysql_instance`",
		Create:      resourceManagedMysqlDatabaseCreate,
		Read:        resourceManagedMysqlDatabaseRead,
		Update:      resourceManagedMysqlDatabaseRead, // chỉ ghi nhận character_set, collation sau khi import
		Delete:      resourceManagedMysqlDatabaseDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(60 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedMysqlDatabaseSchema(),
		CustomizeDiff: customizeManagedMysqlDatabaseDiff,
	}
}

func customizeManagedMysqlDatabaseDiff(diff *schema.ResourceDiff, meta interface{}) error {
	if diff.NewValueKnown("character_set") && diff.NewValueKnown("collation") {
		if charset, collation := diff.Get("character_set").(string), diff.Get("collation").(string); !strings.HasPrefix(collation, charset+"_") {
			return fmt.Errorf("`collation` of character set `%s` must start with `%s_`, got `%s`", charset, charset, collation)
		}
	}
	if diff.Id() == "" {
		return nil
	}
	for _, key := range []string{"character_set", "collation"} {
		// api không trả về 2 trường này nên sau khi import chúng trống, không được tạo lại database
		if old, _ := diff.GetChange(key); old.(string) != "" && diff.HasChange(key) {
			if err := diff.ForceNew(key); err != nil {
				return err
			}
		}
	}
	return nil
}

func resourceManagedMysqlDatabaseCreate(d *schema.ResourceData, meta interface{}) error {
	instanceId := d.Get("instance_id").(string)
	name := d.Get("name").(string)
	timeout := d.Timeout(schema.TimeoutCreate)
	service := getClient(meta).ManagedMysql
	err := withManagedDatabaseInstance(managedMysqlEngine, d, meta, instanceId, timeout, func() error {
		if _, err := service.GetDatabase(instanceId, name); !errors.Is(err, gocmcapiv2.ErrNotFound) {
			if err == nil {
				err = fmt.Errorf("the database already exists")
			}
			return err
		}
		if err := service.CreateDatabase(instanceId, map[string]interface{}{
			"name":          name,
			"character_set": d.Get("character_set").(string),
			"collation":     d.Get("collation").(string),
		}); err != nil {
			return err
		}
		d.SetId(buildManagedDatabaseChildID(instanceId, managedMysqlDatabaseKind, name))
		// api tạo chạy ngầm, trả về trước khi database có trong danh sách
		_, err := waitUntilResourceStatusChanged(d, meta, []string{"created"}, nil, WaitConf{
			Timeout:    minDuration(timeout, 10*time.Minute),
			Delay:      managedDatabaseWaitDelay / 2,
			MinTimeout: managedDatabaseWaitPoll / 4,
		}, func(id string) (any, error) {
			database, err := service.GetDatabase(instanceId, name)
			if errors.Is(err, gocmcapiv2.ErrNotFound) {
				return database, nil
			}
			return database, err
		}, func(obj interface{}) string {
			if obj.(gocmcapiv2.ManagedMysqlDatabase).Name == "" {
				return "creating"
			}
			return "created"
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("error creating MySQL database [%s]: %v", name, err)
	}
	return resourceManagedMysqlDatabaseRead(d, meta)
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func resourceManagedMysqlDatabaseRead(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedMysqlDatabaseKind)
	if err != nil {
		return err
	}
	database, err := getClient(meta).ManagedMysql.GetDatabase(instanceId, name)
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving MySQL database [%s]: %v", d.Id(), err)
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("name", database.Name)
	return nil
}

func resourceManagedMysqlDatabaseDelete(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedMysqlDatabaseKind)
	if err != nil {
		return err
	}
	service := getClient(meta).ManagedMysql
	err = withManagedDatabaseInstance(managedMysqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutDelete), func() error {
		if err := service.DeleteDatabase(instanceId, name); err != nil {
			return err
		}
		// api xóa chạy ngầm, trả về trước khi database bị xóa
		_, err := waitUntilResourceDeleted(d, meta, WaitConf{
			Delay:      managedDatabaseWaitDelay / 2,
			MinTimeout: managedDatabaseWaitPoll / 4,
		}, func(id string) (any, error) {
			return service.GetDatabase(instanceId, name)
		})
		return err
	})
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting MySQL database [%s]: %v", d.Id(), err)
	}
	return nil
}
