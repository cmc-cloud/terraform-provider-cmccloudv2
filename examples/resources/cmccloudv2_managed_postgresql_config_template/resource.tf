resource "cmccloudv2_managed_postgresql_config_template" "prod" {
  name        = "postgresql-prod"
  description = "Settings for production instances"
  configs = {
    "max_connections"  = "300"
    "random_page_cost" = "1.1"
  }
}
