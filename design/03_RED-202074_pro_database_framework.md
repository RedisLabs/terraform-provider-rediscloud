# Pro database resource on the plugin framework

Ticket: [RED-202074](https://redislabs.atlassian.net/browse/RED-202074)
Epic: RED-202040
Date: 2026-11-06
Status: proposed with the pull request
Owner: Reouven Smadja

## TLDR

- `rediscloud_subscription_database` moves from SDKv2 to terraform-plugin-framework on the protocol-v6 mux.
- The public name, attribute names, defaults, and state values stay the same. `subscription_id`, `protocol`, and `port` stay the only schema-level replacements.
- `modules` stays a set attribute. SDKv2 used `ConfigModeAttr`, so a nested block would change configuration syntax and the state type.

## Architecture

The mux serves protocol v6. The framework provider owns this resource. The SDKv2 provider no longer registers it.

```text
terraform (protocol v6)
        |
        +-- framework provider
        |     rediscloud_subscription_database
        |         |
        |         +-- ModifyPlan: version, modules, backup, passwordless
        |         +-- Create -> Update -> Read
        |         +-- client.ApiClient -> rediscloud-go-api
        |
        +-- SDKv2 provider
              other resources, including essentials database
```

Create still cannot send every field, so create is followed by update and then read. Unit tests use the same API client and waiters with the in-memory `testhelpers.FakeAPI` transport.

`alert` and `remote_backup` stay nested blocks with custom collection types. Primitive lists, sets, and maps stay attributes. `modules` is a set of objects with the same custom set type, attached as an attribute rather than a block.

## Decisions

- Nested blocks are used for `alert` and `remote_backup` because those were SDKv2 blocks. The v6 migration preserves the original configuration syntax.
- `modules` stays `modules = [{ name = "..." }]`. A nested block would not match the SDKv2 `ConfigModeAttr` schema. Replacement for a module change is decided in `ModifyPlan`, and only when Redis is below 8. The Framework marks the set optional and computed so Redis 8 can retain the prior set when configuration changes. Adding or removing a bundled module produces an empty plan.
- `redis_version` stays optional and computed. Read writes the API version into it only when state has no value. A planned version that the running version already satisfies does not change state. Upgrade runs only when the prior and planned values are both set, differ, and the actual version is not already the planned one. The `TODO(TF3.0)` comment is unchanged.
- Schema `RequiresReplace` is only `subscription_id`, `protocol`, and `port`.
- SDK defaults are optional, computed, and defaulted. The framework requires computed when a default is set. The default values are unchanged, including empty `client_ssl_certificate` and `periodic_backup_path`.
- `memory_limit_in_gb` and `dataset_size_in_gb` stay mutually exclusive. The deprecated `memory_limit_in_gb` carries the single `ExactlyOneOf` validator. `average_item_size_in_bytes` still conflicts with `ram_percentage`, and `client_ssl_certificate` still conflicts with `client_tls_certificates`. Those checks use configuration, so an omitted default does not conflict.
- The `periodic_backup_path` schema validator checks for the first configured `remote_backup` block. The `time_utc` error text is unchanged.
- A 12-hour backup whose API time is 12 hours from the configured time keeps the configured time.
- Create and Update send configured source CIDRs unchanged, including explicit private ranges. Read reports observed CIDRs even when they match a subscription default. An unrelated update preserves existing restrictions.
- `password` stays sensitive, optional, and computed, without `UseStateForUnknown`. The passwordless conflict uses the planned `enable_passwordless` value, so a configured password is rejected when the plan is passwordless. Turning passwordless off without a password still returns `when disabling passwordless mode, you must provide a 'password'`.
- Read retries database 404s within the read timeout and preserves the ID on error. Delete retries missing reads before sending DELETE and confirms absence through the database endpoint afterwards. A persistent absence before DELETE is an error.
- Create preserves an acknowledged ID and known configuration after a later failure. Failed updates retain the prior state and record any successfully requested engine upgrade so a retry can finish the remaining changes.
- Previously omitted certificates and tags can be empty in SDKv2 state. The Framework preserves that representation during migration. On Redis 8, modules are bundled and refresh preserves the module selection recorded by Terraform.

Pro and Active-Active databases share the `subscription_id/db_id` parser. Essentials retains `ToDatabaseId` for legacy single-segment IDs.

## Implementation

- `provider/pro/resource_pro_database.go` and the model, behavior, mapping, validator, and CRUD files replace `resource_rediscloud_pro_database.go`.
- `provider/framework_provider.go` registers `pro.NewProDatabaseResource`.
- `provider/sdk_provider.go` drops the SDKv2 registration.
- `provider/utils/redis_version.go` exposes `RedisVersionRequestSatisfied` so the SDKv2 diff suppress and the framework plan use one comparison.

## Testing

- Unit tests cover the schema, custom types, plan rules, read mapping, validators, and create/read/update/delete against a fake API.
- Terraform regression tests exercise an in-place Redis version upgrade, module edits, import, and recovery from failed writes.
- `TestProvider`, `TestFrameworkProvider`, and `TestMuxServer` load the mux schema, including this resource.
- `gofmt` and `golangci-lint fmt --diff` report no diff. `go build -buildvcs=false ./...` and `go vet` on the changed packages pass.
- Release PR CI exercises Pro database CRUD and import, a Redis engine upgrade, and migration from the released SDKv2 provider using unchanged configuration and state.

## Operations / follow-ups

- If refresh repeatedly reports that a managed database is missing, check the database ID and reconcile any deletion performed outside Terraform. The provider retains its ID after a failed refresh or deletion check.
- The `TODO(TF3.0)` notes stay: stop writing `redis_version` from read, and make the empty-string certificate, backup, and endpoint fields nullable.
