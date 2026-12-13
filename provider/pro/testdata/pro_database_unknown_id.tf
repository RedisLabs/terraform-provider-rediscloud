resource "terraform_data" "db" {
  input = "1/42"
}

data "test_database" "example" {
  subscription_id = "001"
  id              = terraform_data.db.output
}
