variable "interval" {
  type = string
}

variable "time_utc" {
  type    = string
  default = null
}

resource "test_subscription_database" "db" {
  subscription_id              = 10
  name                         = "example"
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000

  remote_backup {
    interval     = var.interval
    storage_type = "aws-s3"
    storage_path = "s3://bucket/path"
    time_utc     = var.time_utc
  }
}
