variable "rule" {
  type = string
}

resource "test_acl_rule" "reader" {
  name = "reader"
  rule = var.rule
}
