resource "cmccloudv2_managed_postgresql_backup" "before_upgrade" {
  instance_id = cmccloudv2_managed_postgresql_instance.main.id
  name        = "before-upgrade"
}
