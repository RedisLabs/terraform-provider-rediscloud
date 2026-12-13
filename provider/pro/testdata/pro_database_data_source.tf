variable "team" {
  type = string
}

variable "owner" {
  type = string
}

variable "cloud_account_name" {
  type = string
}

variable "subscription_name" {
  type = string
}

variable "password" {
  type      = string
  sensitive = true
}

data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type            = "AWS"
  name                     = var.cloud_account_name
}

resource "rediscloud_subscription" "example" {
  name              = var.subscription_name
  payment_method_id = data.rediscloud_payment_method.card.id
  memory_storage    = "ram"
  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider         = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region                       = "eu-west-1"
      networking_deployment_cidr   = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }
  creation_plan {
    memory_limit_in_gb           = 1
    quantity                     = 1
    replication                  = false
    support_oss_cluster_api      = true
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 1000
  }
}

resource "rediscloud_subscription_database" "example" {
  subscription_id              = rediscloud_subscription.example.id
  name                         = "tf-database"
  protocol                     = "redis"
  memory_limit_in_gb           = 1
  data_persistence             = "none"
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  password                     = var.password
  support_oss_cluster_api      = true
  replication                  = false
  enable_default_user          = true
  query_performance_factor     = "2x"
  tags                         = { team = var.team }

  alert {
    name  = "dataset-size"
    value = 1
  }
}

data "rediscloud_database" "example-by-id" {
  depends_on = [rediscloud_subscription_database.example]

  subscription_id = rediscloud_subscription.example.id
  db_id           = rediscloud_subscription_database.example.db_id
}

data "rediscloud_database" "example-by-name" {
  depends_on = [rediscloud_subscription_database.example]

  subscription_id = rediscloud_subscription.example.id
  name            = rediscloud_subscription_database.example.name
}
