---
page_title: "Direct Iris control planes"
description: |-
  Configure and manage Agent Memory and Identity Service through their direct APIs.
---

# Direct Iris control planes

The `rediscloud_iris_*` resources call the Agent Memory and Identity Service
control planes through the Iris gateway of the account's region. Agent Memory is
at `/v1/iris/agent-memory` and Identity at `/v1/iris/identity` beneath the
gateway URL, which the provider adds itself.

## Finding the gateway

With the Redis Cloud `api_key` and `secret_key` and no other Iris setting, the
provider finds the gateway itself:

```hcl
provider "rediscloud" {
  api_key    = var.api_key
  secret_key = var.secret_key
}
```

On the first Iris request, the provider asks the Redis Cloud global API for the
account's home endpoint, `{ultra_url}/api/ultra/global/v1alpha1/accounts/me`, with
those credentials. It takes the path of `status.home.endpoint` from the answer, for
example `/api/ultra/aws-use1-0`, and adds it to the `ultra_url` host. The scheme
and host of the endpoint in the answer are ignored, so the credentials are only
ever sent to `ultra_url`, and the lookup does not follow redirects.

- `ultra_url`, or `REDISULTRA_URL`, is the origin of the global API and defaults
  to `https://cloud.redis.io`. Give the host only; the provider adds the path.
- The lookup is made once per run and shared by both services. A configuration
  that uses no Iris resource never makes it. A failed lookup is not remembered,
  so the next Iris request asks again, and the request that needed it fails with
  the error.

To name the gateway directly instead, set `iris_url`, or `REDISULTRA_IRIS_URL`, to
its full URL, region path included. It is used as written and nothing is looked up.
`ultra_url` is then ignored. Do not append a service or operation path.

```hcl
provider "rediscloud" {
  iris_url = "https://app.example.com/api/ultra/aws-use1-0"
}
```

## Bearer tokens

An Iris bearer token requires `iris_url`: the gateway is only looked up for
Redis Cloud key and secret authentication. Supply tokens using
`REDISCLOUD_IRIS_AGENT_MEMORY_TOKEN` and `REDISCLOUD_IRIS_IDENTITY_TOKEN`, or the
sensitive provider attributes `iris_agent_memory_token` and `iris_identity_token`.
Configure the bearer tokens for the services you use, or use the Cloud API
credentials described below for gateways that support them.

Iris-only configurations using bearer authentication do not require Redis Cloud
`api_key` and `secret_key`.
Supply those credentials as usual when also managing Redis Cloud resources.
The existing `rediscloud_agent_memory` and `rediscloud_agent_memory_api_key`
resources continue to use Redis Cloud CAPI and its credentials.

## Resources

- `rediscloud_iris_agent_memory` manages a memory store backed by an existing database.
- `rediscloud_iris_agent_memory_type` manages one custom type within a store.
- `rediscloud_iris_identity_api_key` manages a generic Identity Service API key and its grants.

Use the matching resource documentation for configuration examples. Agent Memory
stores and memory types support import; Identity API keys do not.
Use `.id` to reference a resource. The `store_id` input on a memory-type resource
identifies its parent store.
Avoid managing the same remote object through both an Iris and a CAPI resource.

## Native Terraform configuration

Settings use typed Terraform attributes and blocks. No resource accepts JSON
configuration. Simple settings such as TTLs are scalar attributes. Settings that
Iris stores together are nested attributes: `summarization`, `ownership` and
`exclusions`. Repeated memory types, fields and API-key grants are nested blocks.

```hcl
resource "rediscloud_iris_agent_memory" "example" {
  name                         = "application-memory"
  database_id                  = "your-existing-database-id"
  short_memory_ttl_seconds     = 86400
  long_term_memory_ttl_seconds = 31536000

  summarization = {
    enabled          = true
    trigger_strategy = "EVENT_COUNT"
    event_count = {
      threshold    = 20
      retain_count = 10
    }
  }

  exclusions = {
    enabled = true
    built_in_detectors = {
      enabled   = true
      detectors = [{ id = "email", enabled = true }]
    }
  }

  custom_memory_type {
    name               = "preference"
    description        = "Durable user preferences"
    extraction_prompt  = "Extract preferences explicitly stated by the user."
    extraction_enabled = true
    field {
      name        = "topic"
      description = "Preference topic"
      type        = "STRING"
    }
  }
}
```

Omitted scalar settings use the service defaults or retain the current service
value on update. Repeated blocks describe the complete collection. Collection
order does not affect plans. `endpoints` is a native computed set of objects.

A nested attribute is optional and computed: the settings of a store that you do
not configure appear in state, and the parts you leave out keep their current
values. On an existing store, change only what you mean to change, such as a
summarization count, a detector selection or a semantic prompt, without
repeating the unchanged flags and sibling settings. A detector list that you
configure replaces the stored selection, an empty list clears it, and leaving it
out keeps it. Collection order does not affect plans.

On creation, configure the parent enable flags explicitly when supplying those
settings or detectors. Setting a flag to `false` deliberately keeps that group
inactive; omitting the flag does not imply enabling it. `EVENT_COUNT` is the
only summarization trigger strategy that Iris supports today, and the one it
uses when `trigger_strategy` is left out. It needs `event_count`, whose
`threshold` must be greater than its `retain_count`.

Terraform ignores a key inside a nested attribute that the schema does not
declare, so a misspelled key has no effect and raises no error. Check the plan
shows the change you intended.

Inline `custom_memory_type` blocks are an initial creation snapshot. The store
read API omits them, so the provider retains them from configuration and cannot
recover them on import. Use separate `rediscloud_iris_agent_memory_type`
resources for ongoing type CRUD and imports. When importing a store, omit inline
custom types and import those types as separate resources instead.

When creating a store, select the LLM and embedding providers and model names
together. Classification requires its own provider and model name. For example, with
customer-supplied OpenAI credentials:

```hcl
variable "model_api_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "rediscloud_iris_agent_memory" "customer_models" {
  name                      = "customer-models"
  database_id               = "your-existing-database-id"
  llm_provider              = "openai"
  llm_model                 = "gpt-4o-mini"
  llm_api_key               = var.model_api_key
  llm_api_key_version       = 1
  embedding_provider        = "openai"
  embedding_model           = "text-embedding-3-small"
  embedding_api_key         = var.model_api_key
  embedding_api_key_version = 1
}
```

The provider sets the Iris credential discriminator to `API_KEY`; no credential
JSON or discriminator is needed in HCL. Optional classification settings use
`classification_provider`, `classification_model`, `classification_api_key` and
`classification_api_key_version`. Each model selection uses its own provider's
credential requirements. For providers configured by your deployment to need no
credentials, omit both the API key and its version. Iris validates provider and
model availability and whether credentials are required.
Model API keys are write-only sensitive attributes, omitted from plan and state.
Set a positive matching `*_api_key_version` and increment it whenever the key
changes. Credential versions trigger rotation; changing only a write-only value
does not produce a Terraform diff.
Supported same-provider model updates retain the stored credentials; unchanged
provider names, unrelated model settings and API keys need not be repeated.

Store database changes require replacement. Changes to the extraction strategy,
an embedding model or a model provider, or switching a store from platform models
to its own LLM or embedding model, also require replacement. Credential rotation
and supported same-provider LLM model changes use an update. Parent IDs and other
create-only fields require replacement.

A replacement deletes the store and creates a new one with a new ID. The new store
does not carry over the old store's memories or sessions, and anything outside
Terraform that uses the old ID must switch to the new one. To stop an accidental
change from replacing a store, set `lifecycle { prevent_destroy = true }` on the
resource: Terraform then fails the plan instead of replacing the store.

Memory stores wait for `READY` after creation and update. A failed readiness
check retains the identifier and latest observed status in state. Operations
default to a 30-minute deadline; ordinary refresh defaults to five minutes.
All three Iris resources support a native `timeouts` block to override these
deadlines, for example:

```hcl
timeouts {
  create = "45m"
  read   = "2m"
  update = "45m"
  delete = "45m"
}
```

Changing only timeouts updates local Terraform state without an API mutation.
Ordinary refresh reads use the configured `read` timeout. During readiness
polling, individual GET attempts have a one-minute timeout, limited by the
remaining operation deadline. Readiness retries transient read failures until
the operation deadline, except that a store Iris keeps reporting as not found
stops the wait with an error after five minutes. Writes retain the operation
deadline and are never retried automatically.

If Iris cannot provision a new store, it can keep the store with the status
`UNAVAILABLE` and still return an error that omits the store identifier. Terraform
then holds no state for that store and does not track it. A retry creates another
store, so delete the unavailable one through Iris.

Standalone memory types reject description and field changes within the same
store and name. Removal permanently retires that name, including case variants.
If the follow-up read after type creation fails, Terraform retains the creation
response and reports a warning so a transient read failure cannot trigger replacement.
Use a distinct, unused name for a different schema. Do not replace a memory type
under the same name, for example with `terraform apply -replace` or by tainting
it: Terraform deletes the type first, the create then fails with a conflict
because the name is retired, and the type stays deleted. Destroy first disables
extraction, then deletes using the refreshed revision. External document
extractors must also be removed before the service permits deletion.
An existing type can change `extraction_enabled` without configuring its prompt.
Configure extraction when creating a type; Iris cannot add a strategy to an
existing type that was created without one.

Memory-type writes within the same store are serialized by the provider. Writes
include the revision last read from the service. An external conflicting write
produces an error for the next refresh and plan to resolve. The provider does not
retry with a newer revision automatically.

The Identity API key `token` is sensitive and returned only at creation. It is
retained through refresh and update. It is stored unencrypted in the state file,
because sensitive only hides it from command output, so keep the state in an
encrypted backend with restricted access, and mark any output or variable that
carries the token as sensitive. Identity API keys cannot be imported because
the service cannot return an existing token, and removing a key from state without
destroying it, for example with `terraform state rm`, leaves the key active in
Iris, so delete it through Iris if it must stop working. Agent Memory imports
cannot recover model credentials or credential versions; configure those
separately after import.

Iris deletes expired key records, so refresh removes an expired key from state
and Terraform plans to create it again. If `expires_at` is a fixed timestamp that
has already passed, that create fails at apply because Iris rejects past
timestamps; planning the rest of the configuration is unaffected. Change
`expires_at` to a future timestamp, or `0` for a non-expiring key, before
recreating it. Changing the expiry of an existing key, or replacing it by
changing `user_id`, rejects a known past timestamp at plan time, so Iris never
rejects the expiry of a replacement after the old key is deleted.
Terraform never silently extends a key's lifetime.

`expires_at` is a Unix timestamp in seconds, and Terraform has no built-in
function that turns a date into one. The `hashicorp/time` provider has one, which
lets you write the date in readable form. Declare the provider, which needs
Terraform 1.8 or later, and call the function inline:

```hcl
terraform {
  required_providers {
    rediscloud = { source = "RedisLabs/rediscloud" }
    time       = { source = "hashicorp/time", version = ">= 0.11.0" }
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
```

Run `terraform init -upgrade` after adding the provider, because a lock file from
an earlier `init` can pin a version that does not have the function. Use a date
in the future: Iris rejects a timestamp in the past. Do not build the value from
`timestamp()`, which changes on every plan and so keeps changing the key's expiry.
`time_static` and `time_offset` resources from the same provider also expose a
`unix` attribute, for a date that is fixed in state or relative to creation.

Changing `tenant` or `user_id` replaces the key, and Terraform deletes the
current key before it creates the new one. Iris rejects the new key unless every
store in its grants belongs to the new tenant, and the provider cannot check
that, so change the tenant together with its grants. Set
`lifecycle { create_before_destroy = true }` on the resource so that a rejected
replacement leaves the current key in place.

```hcl
resource "rediscloud_iris_identity_api_key" "application" {
  name   = "application-runtime"
  tenant = "tenant-b"

  grant {
    product       = "memory"
    resource_type = "mem-store"
    resource_id   = rediscloud_iris_agent_memory.tenant_b.id
    actions       = ["read", "write"]
  }

  lifecycle {
    create_before_destroy = true
  }
}
```

This moves the key to `tenant-b` and grants it a store that belongs to that
tenant. Terraform creates the new key first and deletes the old one afterwards, so
if Iris rejects the new key the old key stays in place. The new key has a new
token; switch consumers to it, because the old token stops working once the old
key is deleted.

## Replacing Identity API keys

Use a second key resource to issue a new token:

1. Copy the existing resource under a new Terraform label and name, preserving
   its grants, tenant and `user_id` where configured. Apply with both keys present.
2. Switch consumers to the new resource's `token`, deploy and verify them.
3. Remove the old key resource and apply to revoke it.

Both keys remain usable during the handover, subject to their configured expiry.
Each resource creates an independent key with a new subject identity.

## Store deletion

`flush_on_delete` defaults to `false`, retaining short-term sessions when the
store is removed. Set it to `true` to request deletion of those sessions.
Long-term memories are retained by the service in either case.

## Resources deleted outside Terraform

A store, memory type or API key that Iris no longer has is removed from Terraform
state during refresh, with a warning, and the next plan creates it again. Iris
also deletes an API key when it expires, so a missing key may not have been
deleted by anyone.

Only Iris's own answer that the object does not exist counts. A 404 from anything
else, for example a gateway that cannot route the request, is reported as an error
and leaves the object in state, so a routing problem cannot make Terraform forget a
store or create a second one.

- A recreated store has a new ID, and Terraform does not restore the deleted
  store's data. Anything outside Terraform that uses the old ID must switch to
  the new one.
- A memory type deleted on its own cannot be created again, because Iris retires
  its name in that store. Configure a new name. If the whole store was deleted,
  the plan creates the store and its types again.
- A recreated API key has a new token that its consumers must switch to.

## Redis Cloud gateway authentication

Supply the provider's `api_key` and `secret_key`, or `REDISCLOUD_ACCESS_KEY` and
`REDISCLOUD_SECRET_KEY`. The provider finds the gateway as described above, or uses
`iris_url` when it is set.
When no bearer token is supplied for a service, the provider uses
`x-api-key` and `x-api-secret-key` headers. An explicit bearer token takes
precedence. The gateway must support Cloud API authentication for that service.
Identity bearer tokens are issued by the service operator and supplied as
`iris_identity_token`. Creating an API key does not issue that token.
