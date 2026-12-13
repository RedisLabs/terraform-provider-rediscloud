variable "subscription_name_pattern" {
  type = string
}

data "test_subscriptions" "example" {
  filters {
    name_pattern = var.subscription_name_pattern
  }
}
