variable "team" {
  type = string
}

variable "owner" {
  type = string
}

variable "subscription_name" {
  type = string
}

variable "name_prefix" {
  type = string
}

data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

resource "rediscloud_subscription" "example" {
  name              = var.subscription_name
  payment_method    = "credit-card"
  payment_method_id = data.rediscloud_payment_method.card.id
  memory_storage    = "ram"

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider = "AWS"

    region {
      region                     = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
    }
  }

  creation_plan {
    memory_limit_in_gb           = 1
    quantity                     = 1
    replication                  = false
    support_oss_cluster_api      = false
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 1000
    modules                      = []
  }
}

data "rediscloud_subscriptions" "exact" {
  depends_on = [rediscloud_subscription.example]

  filters {
    name = rediscloud_subscription.example.name
  }
}

data "rediscloud_subscriptions" "prefix_regex" {
  depends_on = [rediscloud_subscription.example]

  filters {
    name_pattern = "^${var.name_prefix}.*$"
  }
}

data "rediscloud_subscriptions" "match_all" {
  depends_on = [rediscloud_subscription.example]

  filters {
    name_pattern = ".*"
  }
}

data "rediscloud_subscriptions" "unfiltered" {
  depends_on = [rediscloud_subscription.example]
}

data "rediscloud_subscriptions" "any_filter" {
  depends_on = [rediscloud_subscription.example]

  filters {
    name = "${rediscloud_subscription.example.name}-does-not-exist"
  }

  filters {
    name_pattern = "^${var.name_prefix}.*$"
  }
}

data "rediscloud_subscriptions" "non_matching" {
  depends_on = [rediscloud_subscription.example]

  filters {
    name_pattern = "^${rediscloud_subscription.example.name}-does-not-exist$"
  }
}

output "match_all_and_unfiltered_match" {
  value = data.rediscloud_subscriptions.match_all.subscriptions == data.rediscloud_subscriptions.unfiltered.subscriptions
}

output "match_all_contains_created_subscription" {
  value = contains(
    [for subscription in data.rediscloud_subscriptions.match_all.subscriptions : subscription.name],
    rediscloud_subscription.example.name,
  )
}
