# Redis Ultra databases in the Redis Cloud Terraform provider

**Proposed · Updated December 15, 2026**

Add a Terraform Plugin Framework resource, `rediscloud_ultra_database`, to the existing `RedisLabs/rediscloud` provider. It manages one Redis cache or one Redis Terra primary database in an existing Ultra project and network. The design requires private and public endpoints for each engine. The acceptance matrix tracks which combinations have been verified. The first proof is a read-only import followed by an empty plan with the optional configuration map omitted. The team makes the release decision after reviewing results for each supported combination.

## Table of contents

- [Customer configuration](#customer-configuration)
- [Architecture and lifecycle](#architecture-and-lifecycle)
- [Database feature coverage](#database-feature-coverage)
- [Related Ultra features](#related-ultra-features)
- [Acceptance tests and coverage](#acceptance-tests-and-coverage)
- [Delivery and verification](#delivery-and-verification)

The companion [implementation design](ultra-database-terraform-implementation.md) describes package boundaries, state handling, API behavior and the test harness.

## Customer configuration

The customer selects an engine, project, network, endpoint mode and capacity. Optional operation timeouts let longer provisioning or teardown complete within a caller-defined deadline. The proposed `project_id` identifies the project. The proposed `cell_id` identifies the placement that serves the selected network. Before fixing the public field name and import format, verify how a customer obtains the placement ID from that network and whether both endpoint modes use the same identifier.

The HCL below illustrates the proposed mapping. An opaque network identifier cannot be substituted without a documented mapping. Keep the same resource address for both engines so import, drift detection and recovery follow the same lifecycle. [Ultra concepts](https://redis.io/docs/latest/operate/ultra/concepts/) · [Create and manage databases](https://redis.io/docs/latest/operate/ultra/databases/)

```hcl
resource "rediscloud_ultra_database" "orders" {
  name          = "orders"
  type          = "redis-terra"
  project_id    = var.project_id
  cell_id       = var.network_cell_id
  endpoint_type = "private"
  memory_size   = "10Gi"
  ram_size      = "2Gi"
}
```

This example selects the Enhanced Flex tier. For a Redis cache, select `type = "redis"`. To request a public TLS endpoint, set `endpoint_type = "public"` at creation. The provider reads management credentials from its existing configuration. Database passwords and sample credential values do not belong in this configuration.

## Architecture and lifecycle

```mermaid
flowchart TB
    customer(["Customer runs terraform apply"])
    subgraph provider["Terraform provider · RedisLabs/rediscloud"]
        classic["Redis Cloud (Enterprise) resources"]
        iris["Existing Redis Iris resources"]
        resource["NEW · rediscloud_ultra_database"]
        client(["New DBMS API client"])
        discovery["Existing Iris gateway discovery · proposed reuse"]
        resource ==> client
        client ==> discovery
        iris -.-> discovery
    end
    customer ==>|Engine, project, network and endpoint mode| resource
    discovery -->|Discover account home with provider credentials| gateway["Account gateway"]
    client ==>|Authenticated database requests| gateway
    subgraph cloud["Redis Ultra Cloud"]
        choice["One database in the selected network"]
        cache["Redis · Cache"]
        terra["Redis Terra · Primary database"]
        choice --- cache
        choice --- terra
    end
    gateway ==> choice
    classDef proposed fill:#b7efc5,stroke:#16733d,stroke-width:3px,color:#083b1d
    class resource,client,choice proposed
    style classic stroke:#cc5590,stroke-width:3px
    style iris stroke:#9274c9,stroke-width:3px
    style cloud fill:transparent,stroke:#b96959,stroke-width:4px
    linkStyle 0,1,3,5,8 stroke:#259653,stroke-width:4px
```

The diagram’s DBMS API client is the provider’s Go client for the public Ultra database management API. Redis cache and Redis Terra share its lifecycle methods. The proposal is to reuse Iris’s account-home lookup. Validate the route with the Iris maintainers and prove a read-only database import through the discovered gateway. Each configured provider instance keeps its own credential scope. Send credentials only to the configured HTTPS origin. The data endpoint is where an application connects. Terraform performs management operations through the account gateway, including when the data endpoint is private. [Public Iris gateway guide](https://github.com/RedisLabs/terraform-provider-rediscloud/blob/4e6550682376fcc6a441cda9f7d4c60fdae373b2/docs/guides/iris.md)

On create, the API can accept a database before it is ready. The provider captures the returned ID, polls for the accepted change, and returns state to Terraform when the call completes. A process exit during polling can leave a database without a Terraform state entry. Import adopts an existing database without writing to it. Updates must detect competing edits. Destroy must confirm teardown. The proposed client requires create, read, in-place rename and resize, and asynchronous delete. Prove each operation with customer credentials through the public gateway, including header forwarding and the meaning of an absent ID.

Within one apply, the client may replay a create only with its original key and exact body. After a process exit with no saved ID or key, a fresh apply starts a new create attempt. It can collide with the original name, or create another database if the name or project has changed. Reconcile inventory before running apply again. For a standalone create, the operator identifies the database in the correct project and placement, then imports it. If replacement was interrupted, inspect both the original and replacement IDs in state and inventory before approving any teardown. Whether this is sufficient for preview depends on a fresh-process recovery drill and a human decision.

Refresh preserves the ID and reports an error when the database is missing. A future Ultra-specific exception needs a documented consistency guarantee and tests through the customer gateway. Those tests must distinguish a transient 404 during create, a live or deleting database, a retained terminal deletion record and definitive absence in the original account and placement. A missing-object refresh error can also stop a normal destroy plan before Delete runs. Restore access first. If the database was already removed externally and the API cannot supply authoritative proof, the operator must independently verify its identity and absence before explicitly removing its state entry. Provider-managed destroy verifies teardown separately. A confirmed database with a failed resize stays manageable. Refresh reports the failure and last confirmed size. A plan that still requests the terminally failed target produces an error, even if Terraform sees a size difference. While a resize is pending, planning a different target returns an error. The customer can replan after the operation settles. A customer can apply a different supported size or destroy the object. Returning HCL to the last applied size cannot reset failed remote intent by itself. Retrying the same target requires verified recovery of the original ID.

## Database feature coverage

The inventory covers the published Ultra database guide, the Redis Terra preview capabilities and both endpoint modes required by this proposal. Terraform field names below are proposed. Distinguish an engine capability, a customer-selectable setting and a value observed after provisioning. [Database guide](https://redis.io/docs/latest/operate/ultra/databases/) · [Terra preview capabilities and roadmap](https://redis.io/redis-terra/)

| Product feature | Terraform design and verification |
| --- | --- |
| Redis cache and Redis Terra | Require `type`. Redis serves rebuildable cache data. Terra supplies persistence, synchronous replication and automatic failover. Redis documents its strong consistency guarantee for idempotent commands. The engine supplies these behaviors. An engine change on an existing database **fails during plan** with a migration diagnostic. Test both directions with zero writes. |
| Project and network placement | Require an existing project ID and a placement ID for the selected network. The network determines the cloud and region. Changing placement is destructive. Show the replacement plan and data-loss warning. Changing an established project or placement cell ID requires replacement. An imported legacy object with missing placement retains its ID. Supplying a value later requires a verified match and cannot by itself trigger replacement. When replacing an existing public database, require `endpoint_type = "public"` in HCL before replacement. Set the endpoint mode explicitly before requesting replacement manually or applying a tainted replacement. Terraform can present these cases to the provider as fresh creates with no prior mode. A same-name replacement in the same project can fail while the original owns the name. Check name availability and quota before using `create_before_destroy`. With the default destroy-first order, establish when a name becomes available again. Any replacement with prior state identifying a Flex database, including a project or cell change, requires explicit `ram_size`. Planning with omitted RAM fails before either database is touched. For taint or manual replacement, configure the intended RAM before planning because a fresh create with omitted RAM requests in-memory storage. Document `prevent_destroy` for data the operator needs to protect. |
| Public and private access | Support both modes for **each engine**. New databases default to private. The proposed public path uses a TLS endpoint and a generated database password. Verify endpoint eligibility and the customer password workflow for both engines through the public service. An explicit mode change on an existing database is a planning error. Importing a public database with the mode omitted retains public access and produces an empty plan. |
| Name and dataset size | Require a name and total capacity. Support rename and in-place growth or shrink. Normalize equivalent byte quantities and report rejected resizes with the existing ID. Respect live account allowances and verify capacity changes against the remote database. |
| In-memory, Flex and performance tiers | A new database with omitted `ram_size` uses in-memory storage. For Flex, Standard, Enhanced and Extreme correspond to 10%, 20% and 40% RAM. In-memory uses 100% RAM and displays Enhanced. Removing `ram_size` from an existing Flex configuration retains its RAM share. An explicit RAM size must preserve the existing storage mode and RAM percentage during a resize. The provider rejects an incompatible value during planning, including a RAM-only edit that changes the percentage while total capacity stays fixed. Resizing an existing Flex database preserves the storage mode and RAM share. Imported legacy ratios must round-trip. |
| Search and data model | Redis application data types, JSON and search queries belong to the application. Expose the configurable number of Search workers per shard at create. Distinguish default from explicit zero, map the published choices (Default, 2, 4, 6, 8, 16 and 24) to values confirmed by the API, read configured intent and reject unsupported changes after creation. |
| Cluster topology and availability | Preview uses Redis Cluster, automatic shard count and fixed replicas per shard (one for Redis, two for Terra). Expose the observed shard count and the configured replica count per shard as computed values. Published availability is single-AZ. Confirm a customer offering before enabling any multi-AZ input. |
| Database configuration and eviction | Design for typed eviction policy and an allowlisted set of nonsecret Redis configuration keys with verified read-back for each engine. Treat advanced settings as create-time choices by default. Enable per-key changes or removals only where the customer API documents an update. Test both allowed and blocked edits, preserve server-owned keys and verify import. A workload profile and a Flex memory tier have different meanings. Publish only profiles with supported customer behavior. |
| Readiness, health and recovery | Track provisioning, active, updating, deleting and error states. Compare the accepted and observed configuration, surface failures and distinguish readiness from ongoing health. Report the database ID on timeout. Exercise interruption, external deletion, concurrent update and refresh under a wrong account. |

The console documents defaults of 1 GiB for cache and 10 GiB for Terra and publishes preview size limits. The Terra overview also describes larger capacities. Treat size and count ceilings as account- and offering-dependent. A provider upgrade must be able to refresh an existing database whose size exceeds a current create limit. [Create settings](https://redis.io/docs/latest/operate/ultra/databases/#customize-settings) · [Redis Terra](https://redis.io/redis-terra/)

## Related Ultra features

| Customer workflow | Coverage and ownership |
| --- | --- |
| Quick create, custom create and projects | The console can choose the default project and an existing network or create a network. Terraform takes explicit references so a database destroy preserves shared infrastructure. Document project creation, listing, resource inventory and the lookup of placement IDs. A future composition module can combine separately managed dependencies. [Projects](https://redis.io/docs/latest/operate/ultra/projects/) |
| Private networking | Document AWS VPC peering, nonoverlapping CIDRs, eligible region/AZ and optional custom deployment CIDR. The customer accepts the peering, configures routes and associates the Route 53 private hosted zone. The network and peering have their own lifecycle. The published Terra preview region is AWS US East (N. Virginia). [Networking guide](https://redis.io/docs/latest/operate/ultra/networking/) · [Preview region](https://redis.io/redis-terra/) |
| Connect and credentials | Return the nonsecret endpoint. Document public versus private application access, password reveal for public databases, client-library and CLI examples, and console connection tools including coding-agent setup. Manage database credentials separately from provider API keys. The public endpoint and password-retrieval flow require their own acceptance evidence. Keep passwords and access tokens out of state, logs and outputs. [Connect guide](https://redis.io/docs/latest/operate/ultra/databases/#connect-to-a-database) |
| Database inventory and detail | Cover account- and project-scoped database discovery, name search, current configuration, status, safe import and external drift. Use paginated reads for recovery. Scope the initial managed resource to the database ID. A separately documented data source can expose inventory when a supported lookup is verified. [Database guide](https://redis.io/docs/latest/operate/ultra/databases/#view-your-databases) |
| Monitoring and integrations | Both products expose performance, capacity and resource metrics. Cache adds effectiveness, including keys and expirations. Terra adds availability and replication metrics. Document chart time ranges and refresh, Prometheus scraping, and private DNS zone discovery. Query time series through monitoring tools. Terraform retains stable management values and diagnostic context. [Metrics](https://redis.io/docs/latest/operate/ultra/databases/#monitor-a-database) · [Connectivity details](https://redis.io/docs/latest/operate/ultra/databases/#connect-to-a-database) |
| Account access, cost and preview allowances | Cover role-dependent API access, team membership, API keys and revocation as account workflows. Document console estimates for RAM, vCPU, connections, bandwidth and cost, together with account allowances, usage and billing. Changes to billing, payment or team membership have a separate lifecycle from a database. [Access and roles](https://redis.io/docs/latest/operate/ultra/access/) · [Billing](https://redis.io/docs/latest/operate/ultra/billing/) |

**Availability boundary.** The published Terra roadmap includes multi-AZ, backup/restore, ACLs, encryption at rest, Active-Active and multi-region. Record them for follow-up when their public management contracts become available. A roadmap item or a service accepting a field is insufficient evidence to advertise a current Terraform capability. [Terra roadmap](https://redis.io/redis-terra/)

## Acceptance tests and coverage

Use Go unit tests for schema and conversion, Terraform tests through the normal provider mux with a scripted service, and live acceptance tests against a disposable nonproduction account. The [implementation test plan](ultra-database-terraform-implementation.md#acceptance-tests-and-coverage) specifies assertions, commands and evidence.

| Live case | Application connection | Storage exercised |
| --- | --- | --- |
| Redis cache · private | From a peered AWS VPC | In-memory |
| Redis cache · public | Cluster-aware TLS client outside the VPC | Flex |
| Redis Terra · private | From a peered AWS VPC | Flex |
| Redis Terra · public | Cluster-aware TLS client outside the VPC | In-memory |

For **each row**, create, refresh, check for an empty plan, rename, grow and shrink while preserving the storage tier, introduce and detect drift, import with the endpoint mode omitted, and destroy. On the imported database, require an empty plan for the actual mode. Plan an engine change and a switch to the opposite endpoint mode independently. Both must yield a diagnostic and zero writes. Verify the remote ID, placement, endpoint and data connection separately from Terraform state. Use a unique key for a short application write/read.

In additional live cases, revoke a disposable key and verify that refresh preserves the ID. Delete a separate test-owned database outside Terraform and verify state retention under the default rule. Test automatic removal only if a scoped absence guarantee is confirmed. Exercise placement replacement on test-owned data in two eligible placements. Give the replacement a distinct name when testing quota-blocked create-before-destroy. Test a same-name collision separately in the same project. For each rejected replacement create, assert the specific error, zero deletes and retention of the original ID remotely and in state. Use a fixture when live quotas or a second placement are unavailable and record the missing live evidence. Cover remaining storage tiers, legacy capacities and error paths with fixtures. Record Go statement coverage, executed live cases and skips separately.

## Delivery and verification

1.  **Prove read and import first.**

    First prove an authenticated read identifies the original account and regional scope. Discover the account gateway using a scoped test credential. Import an existing preview database of each available type and obtain an empty plan. Verify that wrong-account access, a revoked key and an unavailable route preserve state.

2.  **Exercise the complete resource.**

    Before enabling mutations, confirm the customer API contract for identity, placement lookup, authorization, retry safety, conditional mutation and authoritative absence. Enable only operations with a verified safe path. Run the four live cases above and the hermetic failure matrix. Capture the tested provider version, engine, endpoint mode, sanitized plan result and confirmed cleanup. Verify that upgrading an existing Cloud or Iris configuration produces an empty plan.

3.  **Present evidence for a human release decision.**

    The team chooses when to publish and reviews any missing coverage. Public documentation must include import, both connection modes, replacement risks and recovery instructions. If a released write path fails, pause affected mutations, preserve state and pin a compatible resource-capable provider that can read the current state. Ship a corrective build that can still read, import and destroy existing resources safely. Verify the fix against state created by the affected version. Users with Ultra resources must stay on a compatible version for recovery.

The [review decisions and open API questions](ultra-database-terraform-implementation.md#review-decisions-and-open-api-questions) summarize the safeguards and the evidence still needed before release.
