variable "ids" { default = [] }

# A key without a grant block, and a key whose dynamic grant block has nothing to iterate over.
resource "rediscloud_iris_identity_api_key" "no_block" {
  name = "no-block"
}

resource "rediscloud_iris_identity_api_key" "empty_dynamic" {
  name = "empty-dynamic"
  dynamic "grant" {
    for_each = var.ids
    content {
      product       = "memory"
      resource_type = "mem-store"
      resource_id   = grant.value
      actions       = ["read"]
    }
  }
}
