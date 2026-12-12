---
page_title: "Redis Cloud: rediscloud_subscriptions"
description: |-
  Pro Subscriptions data source in the Redis Cloud Terraform provider.
---

# Data Source: rediscloud_subscriptions

This data source allows access to a list of existing Pro Subscriptions within your Redis Enterprise Cloud account.

-> **Note:** This data source lists Pro Subscriptions only. See also `rediscloud_active_active_subscription` and `rediscloud_essentials_subscription`.

## Example Usage

The following example returns the Pro Subscription named `Production-primary` or any
Pro Subscription whose name starts with `Production-` and ends with `-DR`.

```hcl
data "rediscloud_subscriptions" "example" {
  filters {
    name = "Production-primary"
  }

  filters {
    name_pattern = "^Production-.*-DR$"
  }
}

output "rediscloud_subscriptions" {
  value = data.rediscloud_subscriptions.example.subscriptions
}
```

Repeat the `filters` block to configure alternatives. A subscription is returned when
any block matches. Omit all `filters` blocks to return every Pro Subscription in the
account.

## Argument Reference

Each optional `filters` block must configure exactly one of:

* `name` - An exact, case-sensitive subscription name. The name must not be empty.
* `name_pattern` - A non-empty, case-sensitive regular expression using Go regular expression syntax. Matching is unanchored by default. Use `^` and `$` to control whether the expression must match the beginning, end, or complete name.

Example `name_pattern` values:

| HCL value | Matches |
| --- | --- |
| `"Production"` | Names containing `Production` anywhere. |
| `"^Production$"` | The exact name `Production`. |
| `"^Production.*"` | Names that start with `Production`. |
| `"-DR$"` | Names that end with `-DR`. |
| `"^Production-[0-9]+$"` | Names such as `Production-1` and `Production-42`. |
| `".*"` | Every subscription name. |
| `"^prod\\.v2\\+\\[blue\\]$"` | The exact name `prod.v2+[blue]`. |

`*` alone is not a valid regular expression. Use `.*` to match any sequence of
characters.

Terraform quoted strings process backslash escapes before passing the value to the
provider. Write `\\` in a quoted HCL string when the regular expression needs one
backslash. For example, `"^prod\\.v2$"` passes the regular expression `^prod\.v2$`,
which matches the exact name `prod.v2`. Terraform heredoc strings can be used when
you want to write regular expression backslashes without doubling them.

## Attributes Reference

* `subscriptions` - A list of matching Pro Subscriptions. The list is empty when no subscription matches any configured filter.

Each subscription entry provides the following attributes:

* `id` - The identifier of the subscription.
* `name` - The name of the subscription.
* `payment_method` - Payment method for the subscription. Either `credit-card` or `marketplace`.
* `payment_method_id` - A valid payment method pre-defined in the current account.
* `memory_storage` - Memory storage preference. Either `ram` or `ram-and-flash`.
* `cloud_provider` - A cloud provider object, documented below.
* `number_of_databases` - The number of databases that are linked to the subscription.
* `status` - Current status of the subscription.
* `customer_managed_key_enabled` - Whether customer managed key encryption is enabled for the subscription.
* `customer_managed_key_deletion_grace_period` - The deletion grace period for the customer managed key, for example `immediate` or `15-minutes`.
* `customer_managed_key_redis_service_account` - The Redis service account principal associated with the subscription. Use this principal to grant access to the customer managed encryption key for GCP subscriptions.
* `customer_managed_key_aws_role_arn` - The ARN of the IAM role used by the subscription to access the AWS KMS customer managed key. Grant this role access to your KMS key through its key policy for AWS subscriptions.
* `public_endpoint_access` - Whether public endpoint access is enabled for databases in the subscription.
* `prometheus_endpoint` - The Prometheus scrape endpoint for databases in the subscription.

The `cloud_provider` object provides the following attributes:

* `provider` - The cloud provider used by the subscription. Either `AWS` or `GCP`.
* `cloud_account_id` - Cloud account identifier. A value of `1` means the subscription uses a Redis internal cloud account.
* `aws_account_id` - AWS account ID associated with the subscription. This attribute applies to AWS subscriptions only.
* `region` - Cloud networking details for each region, documented below.
* `resource_tags` - A string map of tags associated with the subscription's cloud resources. This attribute is populated for Bring Your Own Cloud subscriptions only.

Each `region` entry provides the following attributes:

* `region` - Deployment region as defined by the cloud provider.
* `multiple_availability_zones` - Whether the subscription is deployed across multiple availability zones in the region.
* `networking_vpc_id` - The ID of the VPC where the subscription is deployed.
* `preferred_availability_zones` - The availability zones used by the subscription.
* `networks` - Generated network configuration, documented below.

Each `networks` entry provides the following attributes:

* `networking_subnet_id` - The subnet into which the subscription is deployed.
* `networking_deployment_cidr` - The deployment CIDR for the generated network.
* `networking_vpc_id` - The VPC ID for the generated network.
