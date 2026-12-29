variable "app_password" {
  type      = string
  sensitive = true
}

resource "cmccloudv2_managed_postgresql_role" "app" {
  instance_id      = cmccloudv2_managed_postgresql_instance.main.id
  name             = "app"
  password         = var.app_password
  connection_limit = 50
  member_of        = ["pg_monitor"]
}
