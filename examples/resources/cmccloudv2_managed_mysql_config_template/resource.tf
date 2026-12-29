resource "cmccloudv2_managed_mysql_config_template" "prod" {
  name        = "mysql-prod"
  description = "Settings for production instances"
  configs = {
    "max_connections" = "300"
  }
}
