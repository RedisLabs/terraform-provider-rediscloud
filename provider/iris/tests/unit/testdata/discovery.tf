variable "ultra_url" { type = string }
provider "rediscloud" {
  ultra_url  = var.ultra_url
  api_key    = "test-key"
  secret_key = "test-secret"
}
resource "rediscloud_iris_identity_api_key" "key" {
  name = "local-environment-test"
  grant {
    product       = "memory"
    resource_type = "mem-store"
    resource_id   = "store-1"
    actions       = ["read"]
  }
}
