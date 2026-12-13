terraform {
  required_version = ">= 1.16.0"
}

variable "subscription_id" {
  type    = number
  default = null
}

variable "subscription_name" {
  type    = string
  default = null
}

variable "cloud_account" {
  type    = string
  default = null
}

variable "resource_tags" {
  type    = map(string)
  default = {}
}

variable "create_database" {
  type    = bool
  default = true
}

data "rediscloud_payment_method" "card" {
  count             = var.subscription_id == null ? 1 : 0
  card_type         = "Visa"
  last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  count                    = var.subscription_id == null ? 1 : 0
  exclude_internal_account = true
  provider_type            = "AWS"
  name                     = var.cloud_account
}

resource "rediscloud_subscription" "restore" {
  count             = var.subscription_id == null ? 1 : 0
  name              = var.subscription_name
  payment_method_id = data.rediscloud_payment_method.card[0].id
  cloud_provider {
    provider         = data.rediscloud_cloud_account.account[0].provider_type
    cloud_account_id = data.rediscloud_cloud_account.account[0].id
    resource_tags    = var.resource_tags
    region {
      region                       = "eu-west-1"
      networking_deployment_cidr   = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }

  creation_plan {
    dataset_size_in_gb           = 1
    quantity                     = 1
    replication                  = false
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 1000
  }
}

variable "database_name" { type = string }

resource "rediscloud_subscription_database" "restore" {
  count                        = var.create_database ? 1 : 0
  name                         = var.database_name
  subscription_id              = var.subscription_id != null ? var.subscription_id : tonumber(rediscloud_subscription.restore[0].id)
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
