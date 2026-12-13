resource "rediscloud_iris_identity_api_key" "example" {
  name       = "application-runtime"
  expires_at = 0
  tenant     = "your-tenant"

  grant {
    product       = "memory"
    resource_type = "mem-store"
    resource_id   = rediscloud_iris_agent_memory.example.id
    actions       = ["read", "write"]
  }
}

# A key that expires on a date. The function comes from the hashicorp/time provider, which
# needs Terraform 1.8 or later and must be declared in required_providers.
terraform {
  required_providers {
    time = {
      source  = "hashicorp/time"
      version = ">= 0.11.0"
    }
  }
}

resource "rediscloud_iris_identity_api_key" "temporary" {
  name       = "temporary-access"
  expires_at = provider::time::rfc3339_parse("2030-10-10T00:00:00Z").unix

  grant {
    product       = "memory"
    resource_type = "mem-store"
    resource_id   = rediscloud_iris_agent_memory.example.id
    actions       = ["read"]
  }
}
