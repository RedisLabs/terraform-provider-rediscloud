variable "team" {
  type = string
}

variable "owner" {
  type = string
}

variable "name" {
  type = string
}

variable "cloud_account_name" {
  type = string
}

variable "region" {
  type = string
}

variable "multiple_availability_zones" {
  type = bool
}

data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  provider_type = "AWS"
  name          = var.cloud_account_name
}

resource "rediscloud_subscription" "example" {
  name              = var.name
  payment_method_id = data.rediscloud_payment_method.card.id

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider         = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id

    region {
      region                       = var.region
      networking_deployment_cidr   = "10.0.0.0/24"
      multiple_availability_zones  = var.multiple_availability_zones
      preferred_availability_zones = []
    }
  }

  creation_plan {
    dataset_size_in_gb           = 1
    quantity                     = 1
    replication                  = true
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 1000
  }
}
