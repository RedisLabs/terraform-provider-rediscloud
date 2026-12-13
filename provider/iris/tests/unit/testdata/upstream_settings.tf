variable "iris_url" { type = string }
variable "threshold" { type = number }
variable "mode" { type = string }
variable "detectors" { type = list(string) }

provider "rediscloud" {
  iris_url                = var.iris_url
  iris_agent_memory_token = "memory-token"
}

# What another resource produces is not known during planning once its input changes.
resource "terraform_data" "upstream" {
  input = {
    threshold = var.threshold
    mode      = var.mode
    detectors = var.detectors
  }
}

resource "rediscloud_iris_agent_memory" "store" {
  name        = "upstream-settings"
  database_id = "db-1"
  summarization = {
    enabled          = true
    trigger_strategy = "EVENT_COUNT"
    event_count = {
      threshold    = terraform_data.upstream.output.threshold
      retain_count = 10
    }
  }
  ownership = { mode = terraform_data.upstream.output.mode }
  exclusions = {
    enabled = true
    built_in_detectors = {
      enabled   = true
      detectors = [for id in terraform_data.upstream.output.detectors : { id = id, enabled = true }]
    }
  }
}
