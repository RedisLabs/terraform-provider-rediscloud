variable "subscription_name" {
  type = string
}

data "test_subscriptions" "example" {
  filters {
    name = var.subscription_name
  }
}
