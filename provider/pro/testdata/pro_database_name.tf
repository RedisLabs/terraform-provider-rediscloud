variable "name" {
  type = string
}

variable "redis_version" {
  type    = string
  default = null
}

resource "test_subscription_database" "db" {
  subscription_id              = 10
  name                         = var.name
  redis_version                = var.redis_version
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
}
