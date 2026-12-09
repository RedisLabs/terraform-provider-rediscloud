variable "subscription_name" {
  type = string
}

variable "create_databases" {
  type = bool
}

variable "standard_rules" {
  type = list(string)
}

variable "custom_rules" {
  type = list(string)
}

data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

resource "rediscloud_subscription" "example" {
  name              = var.subscription_name
  payment_method_id = data.rediscloud_payment_method.card.id

  cloud_provider {
    provider = "AWS"
    # Cloud account 1 uses Redis-managed infrastructure.
    cloud_account_id = 1

    region {
      region                       = "eu-west-1"
      networking_deployment_cidr   = "10.0.0.0/24"
      preferred_availability_zones = []
    }
  }

  creation_plan {
    dataset_size_in_gb           = 1
    quantity                     = 2
    replication                  = false
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 1000
  }
}

resource "rediscloud_subscription_database" "standard" {
  count = var.create_databases ? 1 : 0

  subscription_id              = rediscloud_subscription.example.id
  name                         = "${var.subscription_name}-standard"
  dataset_size_in_gb           = 1
  replication                  = false
  support_oss_cluster_api      = false
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  hashing_policy               = var.standard_rules
}

resource "rediscloud_subscription_database" "custom" {
  count = var.create_databases ? 1 : 0

  subscription_id              = rediscloud_subscription.example.id
  name                         = "${var.subscription_name}-custom"
  dataset_size_in_gb           = 1
  replication                  = false
  support_oss_cluster_api      = false
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  hashing_policy               = var.custom_rules
}
