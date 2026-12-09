variable "subscription_id" { type = number }
variable "database_name" { type = string }

resource "rediscloud_subscription_database" "restore" {
  name                         = var.database_name
  subscription_id              = var.subscription_id
  dataset_size_in_gb           = 1
  replication                  = false
  enable_tls                   = true
  source_ips                   = ["192.0.2.1/32"]
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.rediscloud_database_restore.backup]
    }
  }
}

action "rediscloud_database_restore" "backup" {
  config {
    database_id = caller.id
    source_type = "http"
    source_uris = ["https://raw.githubusercontent.com/redis/redis/d2c8a4b91e8c0e6aefd1f5bc0bf582cddbe046b7/tests/assets/hash-ziplist.rdb"]
  }
}
