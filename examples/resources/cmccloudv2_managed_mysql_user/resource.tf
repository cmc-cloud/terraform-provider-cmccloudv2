variable "app_password" {
  type      = string
  sensitive = true
}

resource "cmccloudv2_managed_mysql_user" "app" {
  instance_id       = cmccloudv2_managed_mysql_instance.main.id
  name              = "app"
  host              = "%"
  password          = var.app_password
  global_privileges = ["PROCESS"]

  database_privilege {
    database   = cmccloudv2_managed_mysql_database.orders.name
    privileges = ["SELECT", "INSERT", "UPDATE", "DELETE"]
  }
}
