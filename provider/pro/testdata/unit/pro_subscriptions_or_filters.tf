variable "subscription_name" {
  type = string
}

variable "subscription_name_pattern" {
  type = string
}

data "test_subscriptions" "example" {
  filters {
    name = var.subscription_name
  }

  filters {
    name_pattern = var.subscription_name_pattern
  }
}
