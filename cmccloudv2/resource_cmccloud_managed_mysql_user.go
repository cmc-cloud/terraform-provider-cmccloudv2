package cmccloudv2

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func resourceManagedMysqlUser() *schema.Resource {
	return &schema.Resource{
		Description: "Manages a user and its privileges in a `cmccloudv2_managed_mysql_instance`",
		Create:      resourceManagedMysqlUserCreate,
		Read:        resourceManagedMysqlUserRead,
		Update:      resourceManagedMysqlUserUpdate,
		Delete:      resourceManagedMysqlUserDelete,
		Importer: &schema.ResourceImporter{
			State: schema.ImportStatePassthrough,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(60 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
			Delete: schema.DefaultTimeout(60 * time.Minute),
		},
		SchemaVersion: 1,
		Schema:        managedMysqlUserSchema(),
	}
}

// id của user: <instance_id>/user/<name>/<host>, MySQL phân biệt user theo cả name và host
func parseManagedMysqlUserID(id string) (instanceId, name, host string, err error) {
	parts := strings.Split(id, "/")
	if len(parts) != 4 || parts[0] == "" || parts[1] != "user" || parts[2] == "" || parts[3] == "" {
		return "", "", "", fmt.Errorf("invalid id `%s`, expected format: <instance_id>/user/<name>/<host>", id)
	}
	return parts[0], parts[2], parts[3], nil
}

func getManagedMysqlUserParams(d *schema.ResourceData) map[string]interface{} {
	databases := []map[string]interface{}{}
	for _, item := range d.Get("database_privilege").(*schema.Set).List() {
		block := item.(map[string]interface{})
		databases = append(databases, map[string]interface{}{
			"database":   block["database"].(string),
			"privileges": getStringArrayFromTypeSet(block["privileges"].(*schema.Set)),
		})
	}
	return map[string]interface{}{
		"global_privileges":   getStringArrayFromTypeSet(d.Get("global_privileges").(*schema.Set)),
		"database_privileges": databases,
	}
}

func resourceManagedMysqlUserCreate(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, host := d.Get("instance_id").(string), d.Get("name").(string), d.Get("host").(string)
	params := getManagedMysqlUserParams(d)
	params["name"] = name
	params["host"] = host
	params["password"] = d.Get("password").(string)
	id := strings.Join([]string{instanceId, "user", name, host}, "/")
	err := withManagedDatabaseInstance(managedMysqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutCreate), func() error {
		err := getClient(meta).ManagedMysql.CreateUser(instanceId, params)
		if err != nil && strings.Contains(err.Error(), "User created") {
			// user đã được tạo nhưng cấp quyền lỗi => lưu vào state để lần apply sau tạo lại
			d.SetId(id)
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("error creating MySQL user [%s]: %v", name, err)
	}
	d.SetId(id)
	return resourceManagedMysqlUserRead(d, meta)
}

func resourceManagedMysqlUserRead(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, host, err := parseManagedMysqlUserID(d.Id())
	if err != nil {
		return err
	}
	user, err := getClient(meta).ManagedMysql.GetUser(instanceId, name, host)
	if errors.Is(err, gocmcapiv2.ErrNotFound) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return fmt.Errorf("error retrieving MySQL user [%s]: %v", d.Id(), err)
	}
	databases := []map[string]interface{}{}
	for _, item := range user.DatabasePrivileges {
		databases = append(databases, map[string]interface{}{"database": item.Database, "privileges": item.Privileges})
	}
	_ = d.Set("instance_id", instanceId)
	_ = d.Set("name", user.Name)
	_ = d.Set("host", user.Host)
	_ = d.Set("global_privileges", user.GlobalPrivileges)
	if err := d.Set("database_privilege", databases); err != nil {
		return fmt.Errorf("error setting `database_privilege` of MySQL user [%s]: %v", d.Id(), err)
	}
	return nil
}

func resourceManagedMysqlUserUpdate(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, host, err := parseManagedMysqlUserID(d.Id())
	if err != nil {
		return err
	}
	// api thay thế toàn bộ quyền cũ
	params := getManagedMysqlUserParams(d)
	if d.HasChange("password") {
		params["password"] = d.Get("password").(string)
	}
	err = withManagedDatabaseInstance(managedMysqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutUpdate), func() error {
		return getClient(meta).ManagedMysql.UpdateUser(instanceId, name, host, params)
	})
	if err != nil {
		// giữ state cũ, nếu không mật khẩu mới được ghi vào state dù chưa đổi được
		d.Partial(true)
		return fmt.Errorf("error updating MySQL user [%s]: %v", d.Id(), err)
	}
	return resourceManagedMysqlUserRead(d, meta)
}

func resourceManagedMysqlUserDelete(d *schema.ResourceData, meta interface{}) error {
	instanceId, name, host, err := parseManagedMysqlUserID(d.Id())
	if err != nil {
		return err
	}
	service := getClient(meta).ManagedMysql
	err = withManagedDatabaseInstance(managedMysqlEngine, d, meta, instanceId, d.Timeout(schema.TimeoutDelete), func() error {
		if err := service.DeleteUser(instanceId, name, host); err != nil {
			return err
		}
		// api xóa chạy ngầm, trả về trước khi user bị xóa
		_, err := waitUntilResourceDeleted(d, meta, WaitConf{
			Delay:      managedDatabaseWaitDelay / 2,
			MinTimeout: managedDatabaseWaitPoll / 4,
		}, func(id string) (any, error) {
			return service.GetUser(instanceId, name, host)
		})
		return err
	})
	if err != nil && !errors.Is(err, gocmcapiv2.ErrNotFound) {
		return fmt.Errorf("error deleting MySQL user [%s]: %v", d.Id(), err)
	}
	return nil
}
