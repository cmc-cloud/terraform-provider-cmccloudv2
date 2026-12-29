resource "cmccloudv2_managed_mysql_database" "orders" {
  instance_id   = cmccloudv2_managed_mysql_instance.main.id
  name          = "orders"
  character_set = "utf8mb4"
  collation     = "utf8mb4_unicode_ci"
}
