variable "iris_url" { type = string }
variable "database_id" { default = "db-1" }
variable "partial" { default = false }
variable "edit" { default = "summary_threshold" }

provider "rediscloud" {
  iris_url                = var.iris_url
  iris_agent_memory_token = "memory-token"
}

resource "rediscloud_iris_agent_memory" "store" {
  name        = "partial-settings"
  database_id = var.database_id
  summarization = {
    enabled          = var.partial ? null : true
    trigger_strategy = var.partial ? (var.edit == "summary_trigger" ? "EVENT_COUNT" : null) : "EVENT_COUNT"
    event_count = {
      threshold    = var.partial ? (var.edit == "summary_threshold" ? 200 : null) : 100
      retain_count = var.partial ? (var.edit == "summary_retain" ? 0 : null) : 10
    }
  }
  exclusions = {
    enabled = var.partial ? null : true
    semantic = {
      enabled = var.partial ? (var.edit == "semantic_enabled" ? false : null) : true
      prompt  = var.partial ? (var.edit == "semantic_prompt" ? "new prompt" : null) : "private data"
    }
    built_in_detectors = {
      enabled = var.partial ? (var.edit == "built_in_enabled" ? false : null) : true
      detectors = [{
        id      = "email"
        enabled = true
        action  = var.partial && var.edit == "detector_action" ? "REDACT" : "DROP"
      }]
    }
    custom_detectors = {
      enabled = var.partial ? (var.edit == "custom_enabled" ? false : null) : true
      detectors = [{
        name    = "private"
        enabled = true
        pattern = "secret[0-9]+"
      }]
    }
  }
}
