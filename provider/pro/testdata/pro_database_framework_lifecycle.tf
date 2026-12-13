variable "redis_version" {
  type = string
}

variable "modules" {
  type    = set(object({ name = string }))
  default = null
}

variable "query_performance_factor" {
  type    = string
  default = null
}

resource "test_subscription_database" "db" {
  subscription_id              = 10
  name                         = "example"
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  redis_version                = var.redis_version
  modules                      = var.modules
  query_performance_factor     = var.query_performance_factor
}
