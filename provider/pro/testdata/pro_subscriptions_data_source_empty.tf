variable "name_pattern" {
  type = string
}

data "rediscloud_subscriptions" "example" {
  filters {
    name_pattern = var.name_pattern
  }
}
