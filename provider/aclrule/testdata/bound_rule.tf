variable "name" {
  type = string
}

variable "rule" {
  type = string
}

resource "rediscloud_acl_rule" "test" {
  name = var.name
  rule = var.rule
}

variable "user_password" {
  type      = string
  sensitive = true
}

data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

resource "rediscloud_subscription" "test" {
  name              = var.name
  payment_method_id = data.rediscloud_payment_method.card.id
  cloud_provider {
    provider         = "AWS"
    cloud_account_id = 1
    region {
      region                     = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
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

resource "rediscloud_subscription_database" "test" {
  subscription_id              = rediscloud_subscription.test.id
  name                         = var.name
  protocol                     = "redis"
  dataset_size_in_gb           = 1
  replication                  = false
  data_persistence             = "none"
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  enable_tls                   = true
}

resource "rediscloud_acl_role" "test" {
  name = "${var.name}-role"
  rule {
    name = rediscloud_acl_rule.test.name
    database {
      subscription = rediscloud_subscription.test.id
      database     = rediscloud_subscription_database.test.db_id
    }
  }
}

resource "rediscloud_acl_user" "test" {
  name     = "${var.name}-user"
  password = var.user_password
  role     = rediscloud_acl_role.test.name
}
