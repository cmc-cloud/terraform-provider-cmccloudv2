resource "cmccloudv2_managed_mysql_backup" "before_upgrade" {
  instance_id = cmccloudv2_managed_mysql_instance.main.id
  name        = "before-upgrade"
}
