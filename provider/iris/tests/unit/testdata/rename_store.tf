variable "iris_url" { type = string }
variable "name" { type = string }
variable "ownership_mode" { default = null }
variable "summarization_enabled" { default = null }

provider "rediscloud" {
  iris_url                = var.iris_url
  iris_agent_memory_token = "memory-token"
}

resource "rediscloud_iris_agent_memory" "store" {
  name                  = var.name
  database_id           = "db-1"
  ownership_mode        = var.ownership_mode
  summarization_enabled = var.summarization_enabled
}
