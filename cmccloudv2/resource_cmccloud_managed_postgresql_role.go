package cmccloudv2

import (
	"errors"
	"fmt"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

const managedPostgresqlRoleKind = "role"

func resourceManagedPostgresqlRole() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a role (user) in a `cmccloudv2_managed_postgresql_instance`",
		Create:      resourceManagedPostgresqlRoleCreate,
		Read:        resourceManagedPostgresqlRoleRead,
		Update:      resourceManagedPostgresqlRoleUpdate,
		Delete:      resourceManagedPostgresqlRoleDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(60 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(60 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedPostgresqlRoleSchema(),
	}
}

func getManagedPostgresqlRoleParams(d *schema.ResourceData) map[string]interface{} {
	params := map[string]interface{}{
		"member_of": getStringArrayFromTypeSet(d.Get("member_of").(*schema.Set)),
	}
	for _, key := range []string{"can_login", "inherit", "create_role", "create_db", "bypass_rls", "replication", "connection_limit"} {
		params[key] = d.Get(key)
	}
	return params
}

func resourceManagedPostgresqlRoleCreate(d *schema.ResourceData, meta interface{}) error {
	instanceId := d.Get("instance_id").(string)
	name := d.Get("name").(string)
	params := getManagedPostgresqlRoleParams(d)
	params["name"] = name
	params["password"] = d.Get("password").(string)
	err := withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutCreate), func() error {
		return getClient(meta).ManagedPostgresql.CreateRole(instanceId, params)
	})
	if err != nil {
		return fmt.Errorf("error creating PostgreSQL role [%s]: %v", name, err)
	}
	d.SetId(buildManagedDatabaseChildID(instanceId, managedPostgresqlRoleKind, name))
	return resourceManagedPostgresqlRoleRead(d, meta)
}

func resourceManagedPostgresqlRoleRead(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedPostgresqlRoleKind)
	if err != nil {
		return err
	}
	role, err := getClient(meta).ManagedPostgresql.GetRole(instanceId, name)
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving PostgreSQL role [%s]: %v", d.Id(), err)
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("name", role.Name)
	_ = d.Set("can_login", bool(role.CanLogin))
	_ = d.Set("inherit", bool(role.Inherit))
	_ = d.Set("create_role", bool(role.CreateRole))
	_ = d.Set("create_db", bool(role.CreateDB))
	_ = d.Set("bypass_rls", bool(role.BypassRLS))
	_ = d.Set("replication", bool(role.Replication))
	_ = d.Set("connection_limit", int(role.ConnectionLimit))
	_ = d.Set("member_of", role.MemberOf)
	return nil
}

func resourceManagedPostgresqlRoleUpdate(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedPostgresqlRoleKind)
	if err != nil {
		return err
	}
	params := getManagedPostgresqlRoleParams(d)
	if d.HasChange("password") {
		params["password"] = d.Get("password").(string) // rỗng = giữ mật khẩu cũ
	}
	err = withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutUpdate), func() error {
		return getClient(meta).ManagedPostgresql.UpdateRole(instanceId, name, params)
	})
	if err != nil {
		return fmt.Errorf("error updating PostgreSQL role [%s]: %v", d.Id(), err)
	}
	return resourceManagedPostgresqlRoleRead(d, meta)
}

func resourceManagedPostgresqlRoleDelete(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, err := parseManagedDatabaseChildID(d.Id(), managedPostgresqlRoleKind)
	if err != nil {
		return err
	}
	err = withManagedDatabaseInstance(managedPostgresqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutDelete), func() error {
		return getClient(meta).ManagedPostgresql.DeleteRole(instanceId, name)
	})
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting PostgreSQL role [%s]: %v", d.Id(), err)
	}
	return nil
}
