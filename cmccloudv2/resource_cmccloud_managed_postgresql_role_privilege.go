package cmccloudv2

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func resourceManagedPostgresqlRolePrivilege() *schema.Resource {
	return &schema.Resource{
		Description: "Grants a role access to a database in a `cmccloudv2_managed_postgresql_instance`",
		Create:      resourceManagedPostgresqlRolePrivilegeCreate,
		Read:        resourceManagedPostgresqlRolePrivilegeRead,
		Update:      resourceManagedPostgresqlRolePrivilegeUpdate,
		Delete:      resourceManagedPostgresqlRolePrivilegeDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(60 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(60 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedPostgresqlRolePrivilegeSchema(),
	}
}

func setManagedPostgresqlRolePrivilege(d *schema.ResourceData, meta interface{}, privilege string, timeout time.Duration) error {
	instanceId := d.Get("instance_id").(string)
	return withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, timeout, func() error {
		return getClient(meta).ManagedPostgresql.SetPrivilege(instanceId, d.Get("role").(string), d.Get("database").(string), privilege)
	})
}

func resourceManagedPostgresqlRolePrivilegeCreate(d *schema.ResourceData, meta interface{}) error {
	id := strings.Join([]string{d.Get("instance_id").(string), "role", d.Get("role").(string), "database", d.Get("database").(string)}, "/")
	if err := setManagedPostgresqlRolePrivilege(d, meta, d.Get("privilege").(string), d.Timeout(schema.TimeoutCreate)); err != nil {
		return fmt.Errorf("error setting PostgreSQL role privilege [%s]: %v", id, err)
	}
	d.SetId(id)
	return resourceManagedPostgresqlRolePrivilegeRead(d, meta)
}

func resourceManagedPostgresqlRolePrivilegeRead(d *schema.ResourceData, meta interface{}) error {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 5 || parts[0] == "" || parts[1] != "role" || parts[2] == "" || parts[3] != "database" || parts[4] == "" {
		return fmt.Errorf("invalid id `%s`, expected format: <instance_id>/role/<role>/database/<database>", d.Id())
	}
	instanceId, role, database := parts[0], parts[2], parts[4]
	client := getClient(meta)
	// api quyền không báo lỗi rõ ràng khi role không tồn tại
	_, err := client.ManagedPostgresql.GetRole(instanceId, role)
	privilege := ""
	if err == nil {
		privilege, err = client.ManagedPostgresql.GetPrivilege(instanceId, role, database)
	}
	if errors.Is(err, gocmcapiv2.ErrNotFound) || (err == nil && privilege == "none") {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL role privilege [%s]: %v", d.Id(), err)
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("role", role)
	_ = d.Set("database", database)
	_ = d.Set("privilege", privilege)
	return nil
}

func resourceManagedPostgresqlRolePrivilegeUpdate(d *schema.ResourceData, meta interface{}) error {
	if err := setManagedPostgresqlRolePrivilege(d, meta, d.Get("privilege").(string), d.Timeout(schema.TimeoutUpdate)); err != nil {
		return fmt.Errorf("error setting PostgreSQL role privilege [%s]: %v", d.Id(), err)
	}
	return resourceManagedPostgresqlRolePrivilegeRead(d, meta)
}

func resourceManagedPostgresqlRolePrivilegeDelete(d *schema.ResourceData, meta interface{}) error {
	err := setManagedPostgresqlRolePrivilege(d, meta, "none", d.Timeout(schema.TimeoutDelete))
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error removing PostgreSQL role privilege [%s]: %v", d.Id(), err)
	}
	return nil
}
