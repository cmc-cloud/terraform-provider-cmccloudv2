resource "cmccloudv2_managed_postgresql_database" "orders" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  name        = "orders"
  owner       = cmccloudv2_managed_postgresql_role.app.name
}
