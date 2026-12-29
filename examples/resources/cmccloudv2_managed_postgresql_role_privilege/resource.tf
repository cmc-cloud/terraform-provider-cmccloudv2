resource "cmccloudv2_managed_postgresql_role_privilege" "report_orders" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  role        = cmccloudv2_managed_postgresql_role.report.name
  database    = cmccloudv2_managed_postgresql_database.orders.name
  privilege   = "readonly"
}
