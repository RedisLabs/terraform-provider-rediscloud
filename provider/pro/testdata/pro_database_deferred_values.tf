resource "terraform_data" "input" {
  input = "redisbloom"
}

resource "test_subscription_database" "db" {
  subscription_id              = 10
  name                         = "example"
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  redis_version                = "7.4"
  modules                      = [{ name = terraform_data.input.output }]
  tags                         = { module = terraform_data.input.output }
}
