variable "admin_password" {
  type      = string
  sensitive = true
}

data "cmccloudv2_managed_postgresql_flavor" "small" {
  cpu = 2
  ram = 4
}

# settings used when the instance is created
resource "cmccloudv2_managed_postgresql_config_template" "prod" {
  name = "postgresql-prod"
  configs = {
    "max_connections" = "300"
  }
}

resource "cmccloudv2_managed_postgresql_instance" "main" {
  name             = "pg-main"
  billing_mode     = "monthly"
  version          = "17.12"
  deployment_model = "master-slave"
  flavor_id        = data.cmccloudv2_managed_postgresql_flavor.small.id
  lb_subnet_id     = "f9de9530-1000-43f1-98ec-2c97dc49020f"
  admin_password   = var.admin_password

  volume_size                = 20
  enable_storage_autoscaling = true
  storage_autoscaling_max    = 500

  enable_backup        = true
  backup_creation_cron = "0 2 * * *"
  retention_max_age    = 14
  enable_pitr          = true

  config_template_id = cmccloudv2_managed_postgresql_config_template.prod.id

  # settings changed on the running instance, names are listed in the Configuration page of the portal
  configs = {
    "random_page_cost" = "1.1"
  }
  # set to true to accept changes that restart the nodes one by one
  allow_config_restart = false

  tags {
    key   = "env"
    value = "prod"
  }

  lifecycle {
    # some arguments can only be changed by creating a new instance, which deletes all data
    prevent_destroy = true
  }
}

# create a new instance from a point in time of another instance
resource "cmccloudv2_managed_postgresql_instance" "restored" {
  name               = "pg-restored"
  billing_mode       = cmccloudv2_managed_postgresql_instance.main.billing_mode
  version            = cmccloudv2_managed_postgresql_instance.main.version
  deployment_model   = cmccloudv2_managed_postgresql_instance.main.deployment_model
  flavor_id          = data.cmccloudv2_managed_postgresql_flavor.small.id
  lb_subnet_id       = cmccloudv2_managed_postgresql_instance.main.lb_subnet_id
  config_template_id = cmccloudv2_managed_postgresql_instance.main.config_template_id
  volume_size        = 20

  restore {
    source_instance_id = cmccloudv2_managed_postgresql_instance.main.id
    pitr_time          = "2026-07-01 20:00:00+07:00"
    # or restore from a backup
    # backup_name     = "before-upgrade"
  }
}
