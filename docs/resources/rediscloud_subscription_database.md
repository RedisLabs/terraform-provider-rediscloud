---
page_title: "Redis Cloud: rediscloud_subscription_database"
description: |-
  Database resource in the Redis Cloud Terraform provider
---

# Resource: rediscloud_subscription_database

This resource allows you to manage a database within your Redis Enterprise Cloud account.

-> **Note:** This is for databases within Pro Subscriptions only. See also `rediscloud_active_active_subscription_database` and `rediscloud_essentials_database`.

## Example Usage

```hcl
data "rediscloud_payment_method" "card" {
  card_type = "Visa"
}

resource "rediscloud_subscription" "subscription-resource" {

  name = "subscription-name"
  payment_method = "credit-card"
  payment_method_id = data.rediscloud_payment_method.card.id

  cloud_provider {
    provider = data.rediscloud_cloud_account.account.provider_type
    region {
      region = "eu-west-1"
      multiple_availability_zones = true
      networking_deployment_cidr = "10.0.0.0/24"
      preferred_availability_zones = ["euw1-az1", "euw1-az2", "euw1-az3"]
    }
  }

  // This block needs to be defined for provisioning a new subscription.
  // This allows creation of a well-optimized hardware specification for databases in the cluster
  creation_plan {
    dataset_size_in_gb = 15
    quantity = 1
    replication=true
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 20000
  }
}

// The primary database to provision
resource "rediscloud_subscription_database" "database-resource" {
    subscription_id = rediscloud_subscription.subscription-resource.id
    name = "database-name"
    dataset_size_in_gb = 15
    data_persistence = "aof-every-write"
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 20000
    replication = true
    
    alert {
      name = "dataset-size"
      value = 1
    }
  
    tags = {
      "market" = "emea"
    }
}
```

## Argument Reference

The following arguments are supported:

* `subscription_id` - (Required) The ID of the subscription to create the database in. **Modifying this attribute will force creation of a new resource.**
* `name` - (Required) A meaningful name to identify the database
* `redis_version` - (Optional) The requested Redis version of the database. If omitted, the Redis version will be the default. May differ if `auto_minor_version_upgrade` is set to `true`. Use `redis_version_actual` to fetch the Redis version used by the database.
* `throughput_measurement_by` - (Required) Throughput measurement method that will be used by your databases. Either `number-of-shards` or `operations-per-second`. **`number-of-shards` is deprecated and only supported for legacy deployments.**
* `throughput_measurement_value` - (Required) Throughput value (as applies to selected measurement method)
* `memory_limit_in_gb` - (Optional -  **Required if `dataset_size_in_gb` is unset**) Maximum memory usage for this specific database, including replication and other overhead. **Deprecated: `memory_limit_in_gb` is deprecated and will be removed in the next major version of the provider. Use `dataset_size_in_gb` instead.** It is not possible to import a database with this attribute set.
* `dataset_size_in_gb` - (Optional - **Required if `memory_limit_in_gb` is unset**) The maximum amount of data in the dataset for this specific database is in GB
* `protocol` - (Optional) The protocol that will be used to access the database, (either ‘redis’ or ‘memcached’) Default: ‘redis’. **Modifying this attribute will force creation of a new resource.**
* `support_oss_cluster_api` - (Optional) Support Redis open-source (OSS) Cluster API. Default: ‘false’
* `resp_version` - (Optional) Either `resp2` or `resp3`. Database's RESP version. Must be compatible with the Redis version.
* `external_endpoint_for_oss_cluster_api` - (Optional) Should use the external endpoint for open-source (OSS) Cluster API.
  Can only be enabled if OSS Cluster API support is enabled. Default: 'false'
* `client_ssl_certificate` - (Optional) SSL certificate to authenticate user connections, conflicts with `client_tls_certificates`. **Deprecated: `client_ssl_certificate` is deprecated and will be removed in the next major version of the provider. Use `client_tls_certificates` instead.** A warning is shown on plan and apply only when this value is non-empty.
* `client_tls_certificates` - (Optional) A list of TLS certificates to authenticate user connections, conflicts with `client_ssl_certificate`
* `periodic_backup_path` - (Optional) Path that will be used to store database backup files. **Deprecated: `periodic_backup_path` is deprecated and will be removed in the next major version of the provider. Use the `remote_backup` block instead.**
* `replica_of` - (Optional) Set of Redis database URIs, in the format `redis://user:password@host:port`, that this
  database will be a replica of. If the URI provided is a Redis Cloud resource, only host and port should be provided.
* `modules` - (Optional) A list of modules objects, documented below. **Don’t specify modules for DB versions 8 and above. All capabilities are bundled in the DB by default.**
* `alert` - (Optional) A block defining Redis database alert, documented below, can be specified multiple times
* `data_persistence` - (Optional) Rate of database's storage data persistence (either: 'none', 'aof-every-1-second', 'aof-every-write', 'snapshot-every-1-hour', 'snapshot-every-6-hours' or 'snapshot-every-12-hours'). Default: ‘none’
* `data_eviction` - (Optional) The data items eviction policy (either: 'allkeys-lru', 'allkeys-lfu', 'allkeys-random', 'volatile-lru', 'volatile-lfu', 'volatile-random', 'volatile-ttl' or 'noeviction'). Default: 'volatile-lru'
* `password` - (Optional) Password to access the database. If omitted (and `enable_passwordless` is false), a random 32 character long alphanumeric password will be automatically generated. Cannot be set when `enable_passwordless` is `true`
* `enable_passwordless` - (Optional) When `true`, the database is configured without a password. Only valid when the subscription has `public_endpoint_access` disabled. Cannot be `true` when `password` is set. Default: `false`
* `replication` - (Optional) Databases replication. Default: ‘true’
* `average_item_size_in_bytes` - (Optional) Relevant only to ram-and-flash clusters. Estimated average size (measured in bytes)
  of the items stored in the database. Default: 1000.
**Deprecated: `average_item_size_in_bytes` is deprecated and will be removed in the next major version of the provider. Use `ram_percentage` instead.**
* `ram_percentage` - (Optional) Relevant only to ram-and-flash subscriptions. The percentage of data to be stored in RAM. Must be between 10 and 50 in steps of 10 (10, 20, 30, 40, 50). Default: 20
* `source_ips` - (Optional) List of source IP addresses or subnet masks that are allowed to connect to the database (example: ['192.168.10.0/32', '192.168.12.0/24']). When not specified, the default behavior depends on the subscription's `public_endpoint_access` setting: if `false`, defaults to RFC1918 private IP ranges (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10); if `true`, defaults to 0.0.0.0/0 (unrestricted public access)
* `hashing_policy` - (Optional) Ordered list of regular expression rules to shard the database by.
  Rules are evaluated in order, and the first matching rule supplies the hash tag.
  This cannot be set when `support_oss_cluster_api` is set to true.

  On creation, a nonempty list selects regex hashing before the rules are applied. The canonical built-in
  pair selects Standard regex hashing; other rules select Custom regex hashing, subject to account support.
  Omitting this attribute, setting it to `null`, or providing `[]` lets Redis Cloud choose its default hashing mode.

  For an existing database, omission, `null`, or `[]` preserves the existing policy. An empty list does not
  clear custom rules and can leave a recurring plan difference when custom rules remain in state.
  Omit the attribute or use `null` to preserve those rules without requesting an empty list.
  To restore the built-in Standard regex rules, configure the pair explicitly:

  ```hcl
  hashing_policy = [
    ".*\\{(?<tag>.*)\\}.*",
    "(?<tag>.*)",
  ]
  ```

  Hashing rules are sent when applying a configured policy change, including drift detected during planning.
  Unrelated database updates do not resend the policy. Empty policy state does not identify the hashing mode.
  An existing database cannot switch between Redis OSS hashing and regex hashing through an update.
  See [Migrating between Redis OSS and regex hashing](#migrating-between-redis-oss-and-regex-hashing)
  to move an existing database to the other hashing mode.

  **Warning:** Changing the hashing policy can permanently delete all existing database data, including
  when resetting to Standard rules or changing, reordering, inserting, or deleting rules. Terraform can
  show these operations as an in-place update even when Redis Cloud clears the data. Back up or migrate
  data before applying a policy change. See the [Redis Cloud hashing policy documentation](https://redis.io/docs/latest/operate/rc/databases/configuration/clustering/#custom-hashing-policy).
* `enable_tls` - (Optional) Use TLS for authentication. Default: ‘false’
* `port` - (Optional) TCP port on which the database is available - must be between 10000 and 19999. **Modifying this attribute will force creation of a new resource.**
* `remote_backup` (Optional) Specifies the backup options for the database, documented below
* `enable_default_user` (Optional) When `true` enables connecting to the database with the default user. Default `true`.
* `auto_minor_version_upgrade` - (Optional) Automatically upgrades the database to newer minor versions within the same major release. Applies to version 8.4 and above. Default: `true`.
* `tags` - (Optional) A string/string map of Tags to associate with this database. Note that all keys and values must be lowercase.
* `query_performance_factor` - (Optional) The query performance factor adds extra compute power specifically for search and query databases. You can increase your queries per second by the selected factor. Valid values are "Standard" or multiples of 2, e.g. 2x, 4x, 6x, 8x.

The `alert` block supports:

* `name` (Required) - Alert name. (either: 'dataset-size', 'datasets-size', 'throughput-higher-than', 'throughput-lower-than', 'latency', 'syncsource-error', 'syncsource-lag' or 'connections-limit') 
* `value` (Required) - Alert value

The `modules` list supports:

* `name` (Required) - Name of the Redis database module to enable. **Modifying this attribute will force creation of a new resource.**

  Example:
  
  ```hcl
    modules = [
        {
          "name": "RedisJSON"
        },
        {
          "name": "RedisBloom"
        }
    ]
  ```

The `remote_backup` block supports:

* `interval` (Required) - Defines the interval between backups. Should be in the following format 'every-x-hours'. x is one of [24,12,6,4,2,1]. For example: 'every-4-hours'
* `time_utc` (Optional) - Defines the hour automatic backups are made - only applicable when the interval is `every-12-hours` or `every-24-hours`. For example: '14:00'
* `storage_type` (Required) - Defines the provider of the storage location
* `storage_path` (Required) - Defines a URI representing the backup storage location

### Timeouts

The `timeouts` block allows you to specify [timeouts](https://www.terraform.io/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 30 mins) Used when creating the database
* `update` - (Defaults to 30 mins) Used when updating the database
* `delete` - (Defaults to 10 mins) Used when destroying the database

## Attribute reference

* `db_id` - Identifier of the database created
* `public_endpoint` - Public endpoint to access the database
* `private_endpoint` - Private endpoint to access the database
* `redis_version_actual` - The Redis version of the database. Can differ from `redis_version` if `auto_minor_version_upgrade` is set to `true`

## Migrating between Redis OSS and regex hashing

Moving between Redis OSS hashing and either Standard or Custom regex hashing requires a new database.
Keep the original database managed by Terraform until the migration and application cutover are complete.

1. Add a separate `rediscloud_subscription_database` resource with a distinct Terraform resource name and
   database name. Configure its capacity, connectivity, and security settings for your application.
   For Standard regex hashing, set `hashing_policy` to the built-in pair shown above. For Custom regex
   hashing, supply the desired rules on an account that supports Custom hashing. To use Redis OSS hashing,
   omit `hashing_policy` on an account whose default is Redis OSS hashing. This resource does not expose a
   setting that forces Redis OSS hashing, so omission alone does not guarantee that mode on every account.
2. Review and apply a plan that creates the new database while retaining the original database.
   Confirm the new database's hashing policy in Redis Cloud before transferring data.
3. Transfer the data to the new database. For example, [back up the original database](https://redis.io/docs/latest/operate/rc/databases/back-up-data/)
   and [import the backup into the new database](https://redis.io/docs/latest/operate/rc/databases/import-data/).
   Pause application writes before the final backup and keep them paused through cutover, or use a
   migration method that captures writes made during the transfer. Validate the migrated data and your
   application's hash-tag and multi-key behavior against the new policy.
4. Update application connections to use the new database's endpoint and credentials, then verify the
   application works with the new database. Remove the original resource from the Terraform configuration
   only after cutover and validation are complete. Review the deletion plan before applying it.

Standard-to-Custom and Custom-to-Standard regex changes can be applied to an existing database when the
account supports them, but they can delete its data. Use the same migration procedure when you need to
preserve data across those changes.

## Import
`rediscloud_subscription_database` can be imported using the ID of the subscription and the ID of the database in the format {subscription ID}/{database ID}, e.g.

```
$ terraform import rediscloud_subscription_database.database-resource 123456/12345678
```

Note: Due to constraints in the Redis Cloud API, the `memory_limit_in_gb` cannot be set during imports as it is deprecated. If you need to set the `memory_limit_in_gb` attribute, you will need to create a new database resource. It is recommended to use the `dataset_size_in_gb` attribute instead since imports are supported.

To update an existing configuration for a database which uses the `memory_limit_in_gb` field to use `dataset_size_in_gb`, you need to remove it from the state and import the resource again. e.g.

```
$ terraform state rm rediscloud_subscription_database.database-resource
(Update the configuration to use `dataset_size_in_gb` instead of `memory_limit_in_gb`)
$ terraform import rediscloud_subscription_database.database-resource 123456/12345678
```
