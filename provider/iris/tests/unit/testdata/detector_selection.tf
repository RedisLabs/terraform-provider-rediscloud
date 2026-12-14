variable "iris_url" { type = string }
variable "selection" { type = string }

provider "rediscloud" {
  iris_url                = var.iris_url
  iris_agent_memory_token = "memory-token"
}

resource "rediscloud_iris_agent_memory" "store" {
  name        = "detector-selection"
  database_id = "db-1"
  exclusions = {
    enabled = true
    built_in_detectors = {
      enabled   = true
      detectors = var.selection == "omit" ? null : [for id in(var.selection == "clear" ? [] : ["email"]) : { id = id, enabled = true }]
    }
  }
}
