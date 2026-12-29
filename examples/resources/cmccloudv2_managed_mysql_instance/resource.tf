data "cmccloudv2_managed_mysql_flavor" "small" {
  cpu = 2
  ram = 4
}

resource "cmccloudv2_managed_mysql_instance" "main" {
  name         = "mysql-main"
  billing_mode = "monthly"
  version      = "8.0.46-38.1"
  mode         = "cluster"
  cluster_size = 3
  flavor_id    = data.cmccloudv2_managed_mysql_flavor.small.id
  lb_subnet_id = "f9de9530-1000-43f1-98ec-2c97dc49020f"

  volume_type                = "highio"
  volume_size                = 20
  enable_storage_autoscaling = true
  storage_autoscaling_max    = 500

  enable_backup        = true
  backup_creation_cron = "0 2 * * *"
  retention_max_age    = 14
  enable_pitr          = true

  # only these networks can connect to the instance
  lb_source_cidrs = ["10.0.0.0/8"]

  # settings changed on the running instance, names are listed in the Configuration page of the portal
  configs = {
    "max_connections" = "300"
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

# create a new instance from a backup of another instance
resource "cmccloudv2_managed_mysql_instance" "restored" {
  name         = "mysql-restored"
  billing_mode = cmccloudv2_managed_mysql_instance.main.billing_mode
  version      = cmccloudv2_managed_mysql_instance.main.version
  mode         = cmccloudv2_managed_mysql_instance.main.mode
  cluster_size = cmccloudv2_managed_mysql_instance.main.cluster_size
  flavor_id    = data.cmccloudv2_managed_mysql_flavor.small.id
  lb_subnet_id = cmccloudv2_managed_mysql_instance.main.lb_subnet_id
  volume_type  = cmccloudv2_managed_mysql_instance.main.volume_type
  volume_size  = 20

  restore {
    source_instance_id = cmccloudv2_managed_mysql_instance.main.id
    backup_name        = "before-upgrade"
    # optional, restore to a point in time after the backup
    # pitr_time        = "2026-07-01 20:00:00+07:00"
  }
}
