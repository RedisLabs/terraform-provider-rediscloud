# Used in place of database.tf when REDISCLOUD_IRIS_DATABASE_ID names an existing database, which
# the test neither creates nor destroys. The test sets TF_VAR_database_id to that ID.
variable "database_id" { type = string }

locals {
  database_id = var.database_id
}
