# Declares the variable that database.tf reads. The scenario files declare it themselves, so
# this file is only assembled into the infrastructure-only directory used by the final step
# that removes a store while its database and subscription remain.
variable "name" { type = string }
