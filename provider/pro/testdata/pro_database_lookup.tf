variable "db_id" {
  type    = number
  default = null
}

variable "name" {
  type    = string
  default = null
}

variable "protocol" {
  type    = string
  default = null
}

variable "region" {
  type    = string
  default = null
}

resource "terraform_data" "subscription_id" {
  input = "001"
}

data "rediscloud_database" "example" {
  subscription_id = terraform_data.subscription_id.output
  db_id           = var.db_id
  name            = var.name
  protocol        = var.protocol
  region          = var.region
}

output "alert_count" {
  value = length(data.rediscloud_database.example.alert)
}

output "module_names" {
  value = join(",", data.rediscloud_database.example.module[*].name)
}

output "backup_status" {
  value = one(data.rediscloud_database.example.latest_backup_status)
}

output "tags" {
  value = data.rediscloud_database.example.tags
}
