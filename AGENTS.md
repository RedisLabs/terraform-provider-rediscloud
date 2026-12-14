# Repository guide

Use this file for conventions that apply across the repository. Put procedures
for a particular kind of work in a skill under `.agents/skills/` so they are
loaded only when they are relevant.

## What this repository contains

`terraform-provider-rediscloud` is a Go Terraform provider. The provider is
being moved incrementally from `terraform-plugin-sdk/v2` to
`terraform-plugin-framework`. Until that migration finishes, the SDK and
Framework providers run together behind a protocol-v6 mux, in which the SDK
provider is upgraded from protocol v5 with `tf5to6server`.

The main directories are:

- `provider/` contains provider code and tests. Framework implementations are
  normally grouped by resource family.
- `docs/` contains Terraform Registry documentation. Do not put internal
  engineering notes there.
- `playground/` is the gitignored location for manual Terraform configurations.
- `scripts/` contains repository automation.
- `bin/` receives local build output and the Terraform development override.

## Provider engineering caveats

Use this section for non-obvious SDK behaviour, backend characteristics,
Terraform semantics, and similar cross-cutting facts that are easy to miss
during otherwise unrelated provider work. Keep each entry independent and
actionable. Put multi-step procedures in a task skill instead.

- **SDKv2 waiter results.** `retry.StateChangeConf` treats a nil refresh result
  as not found and increments `NotFoundChecks` before evaluating the returned
  state. Return a non-nil result when the refresh should remain pending. Return
  nil only when absence is intentional.
- **Data-source verification in Terraform tests.** When a unit or acceptance
  test creates a resource and verifies it through a data source, add an explicit
  `depends_on` in the `data` block listing the resource being verified. Keep this
  explicit even when an attribute reference already implies the dependency, so
  the fixture makes it clear that verification must follow resource creation or
  updates. This rule applies to tests that run Terraform. Exclude setup lookups
  that supply inputs for resource creation, such as payment-method data sources.
- **Active-Active PrivateLink placement.** Subscription provisioning chooses
  the Availability Zone, and some AZs do not support Redis Cloud PrivateLink.
  Coordinate acceptance-test region choices with RCP so PrivateLink is supported
  in every AZ that provisioning may select. The AA PrivateLink fixtures currently
  use `eu-west-3` and `eu-central-1`. Keep the region lists in the creation and
  deletion fixtures identical so the deletion step does not also request
  subscription region changes.
- **Out-of-band deletion.** Treat a Redis Cloud resource that is missing during
  Read as an error. Resources recorded in Terraform state are expected to be
  managed exclusively through Terraform, so do not clear the resource ID to
  accept a deletion performed outside Terraform. Retry absence first where
  backend reads may be eventually consistent. Clearing the ID remains
  appropriate after a successful provider-managed Delete.

  Apply this rule to new resources and SDKv2-to-Framework migrations that call
  the Redis Cloud API. The migration skill lists intentional changes to SDKv2
  behavior, including this rule, in its [migration exceptions](.agents/skills/migrate-to-plugin-framework/SKILL.md#migration-exceptions).

  The `rediscloud_iris_*` resources are the exception. They call the Iris
  services directly, whose reads are strongly consistent and whose deletes are
  irreversible: a read after a successful create finds the object, and a read
  after a successful delete returns 404 and keeps returning it. A 404 that
  carries Iris's own `resource-not-found` problem (`client.IrisNotFound`)
  therefore removes the resource from state with a warning. Any other 404, such
  as a gateway that cannot route the request, is an error and keeps the state.
  Do not extend this exception to resources that read through the Redis Cloud
  API.

## Implementation comments

Comment contracts that Go types and the surrounding control flow do not make
obvious. Primitive values and generic callback results can carry state-machine
or protocol meaning that is easy to lose during later refactoring. When adding
or changing such code:

- Document each semantic value where it is defined. State whether it comes from
  an external API or exists only to control provider logic.
- Document defaults, precedence, and aggregation where values are combined or
  conditionally preserved, especially when response ordering or callback
  conventions affect correctness.
- Before handing off the change, inspect new callback signatures, sentinel
  returns, state collections, and accumulators for hidden contracts that a
  future maintainer could otherwise simplify incorrectly.

Comment mechanics when their intent, purpose or constraint is not obvious from the
surrounding code. Explain why the code uses that value, ordering, fallback, or
operation rather than merely paraphrasing what it does.

## Build and test commands

- Run `make build` to compile the provider and create
  `bin/developer_overrides.tfrc`.
- Run `golangci-lint fmt --diff` to check Go formatting without changing files.
- Run `go build ./...` and `go vet ./...` for repository-wide compilation and
  static checks.
- Run `go test ./...` for unit tests.
- Run `make testacc` only with a configured Redis Cloud test account. Acceptance
  tests set `TF_ACC=1` and make real API calls.

If the default caches are not writable, point `GOCACHE` and
`GOLANGCI_LINT_CACHE` at writable directories under `/tmp`. Terraform-based
tests may also need to run outside a restricted command sandbox because they
start a provider process and communicate with it over a local socket.

For manual testing, build the provider and then export:

```sh
export TF_CLI_CONFIG_FILE="$PWD/bin/developer_overrides.tfrc"
```

Terraform will then use the local provider binary for configurations under
`playground/`.

## Changelog entries

Document user-visible changes in `CHANGELOG.md`. A behavioral change that may
break an existing workflow must state both what changes and why the new behavior
is intentional. Describe the user-visible impact and any action users must take.
A fact-only entry is not sufficient.

## Verify resource deletion

Confirm asynchronous deletion through the resource's own API before removing it
from Terraform state. Task completion and parent readiness do not prove that the
resource is gone. Keep the resource in state if verification fails or times out
so Terraform can retry deletion. Use the configured Delete timeout for the request
and every subsequent wait.

Include an explicit final deletion step in resource acceptance tests. Verify
absence through the resource's API while any parent resources still exist.
Parent cleanup can hide an incomplete child deletion.

## Branches and pull requests

Base ordinary work on the newest active `release/<x.y.z>` branch and target the
same branch with the pull request. Do not assume that a release branch remembered
from an earlier task is still current. Fetch first, list `origin/release/*`, and
compare their semantic versions. Ask when multiple branches appear active or the
newest branch already looks released.

Work may be parked on `main` before its release branch exists. Move that work to
the appropriate release branch once the branch is created. Feature branches do
not normally target `main`; the release branch itself is what later merges into
`main`.

For stacked work, base each child branch and pull request on its immediate parent
branch. Verify that helpers or packages expected from the parent are actually
present before starting the child migration.

When splitting work into multiple or stacked PRs, keep each PR self-contained
relative to its base. Defer helpers, callbacks, extension points, and other
implementation logic needed only by a follow-up PR to that follow-up. Keeping
implementation changes alongside the behavior that requires them makes it clear
why they are needed and what purpose they serve. Each PR should have a complete
purpose and justification because the planned follow-ups might change or never
merge.

`.github/workflows/terraform_provider_pr.yml` defines the branches for which pull
request checks run. `RELEASE_PROCESS.md` describes the separate process of
merging a completed release branch into `main`.

## Pull request comments

Post every PR comment as a review comment attached to a specific line in a
changed file. Do not put feedback in top-level PR conversation comments or review
bodies. Give each independent topic its own thread and keep follow-up replies in
that thread.

For general feedback about the entire PR, attach the comment to a commentable
line in the first file shown under Files changed. Explicitly label it as a
general PR comment and state that it is attached to the file only to provide a
thread and resolution controls.

GitHub's top-level PR comments and review bodies do not support the per-topic
threads and resolution controls provided by line comments. Separate threads let
several conversations proceed in parallel and make it clear which requests are
pending and which have been resolved.

Address each distinct review request in a separate commit. Reply in the original
thread with a link to that commit and a brief explanation of how it resolves the
concern. If you disagree, explain the trade-off in the thread so the reviewer
can evaluate it before resolution.

## System ownership

The provider calls the public Redis Cloud API through
`github.com/RedisLabs/rediscloud-go-api`. Several services participate behind
that API, and their ownership matters when behaviour differs between the public
API and the console:

- Subscription Manager, also called SM or Garantia, owns the primary data and
  the core account, subscription, database, and cluster behaviour.
- `sm-cloud-api`, commonly called CAPI, is the public API gateway. It reads from
  an SM database replica and sends asynchronous writes to SM.
- `sm-das` provides a separate GraphQL read interface over SM-owned data for
  internal tooling.
- RCP provisions dedicated clusters in customer cloud accounts and synchronises
  their state with SM.
- `cloud-ui` is the web console and calls SM's session-authenticated API rather
  than CAPI.
- `rediscloud-go-api` is the Go client used by this provider to reach CAPI.

The console and this provider therefore exercise different read paths. Do not
infer public API behaviour solely from the console. In particular, API list
responses can arrive in an unspecified order even when the console's backend
sorts the same data. Terraform code that stores an ordered collection must impose
a stable order itself.

When investigating backend behaviour, first look for an existing local checkout
of the owning service and verify claims against its code. If a required checkout
cannot be found, ask the user for its location or for the missing repository to
be made available. Do not clone a service repository solely for the current work
session. Architecture prose can lag behind deployed behaviour.

## Task skills

Recurring workflows live as Agent Skills:

| Skill | Use it for |
| --- | --- |
| `migrate-to-plugin-framework` | Migrating an SDKv2 resource or data source, or adding a new Framework implementation. |
| [terraform-provider-release](.agents/skills/terraform-provider-release/SKILL.md) | Answer release questions, verify readiness, or carry out a stable provider release. |
| [terraform-provider-migration-reviewer](.agents/skills/terraform-provider-migration-reviewer/SKILL.md) | Review migration compatibility and CI coverage, or walk through a migration step by step. |
| [terraform-provider-testing](.agents/skills/terraform-provider-testing/SKILL.md) | Select and verify automated and manual tests for provider features, fixes and migrations. |
| [write-terraform-unit-tests](.agents/skills/write-terraform-unit-tests/SKILL.md) | Read before writing or refactoring fake-API-backed Terraform resource or data-source unit tests, including during migrations. |

Skills are stored at `.agents/skills/<skill-name>/SKILL.md`. When adding or
changing a skill, validate it with the available Agent Skills validator.

## Maintaining repository guidance

- Keep repository-wide facts here and task-specific procedures in their skill.
- Record durable decisions and non-obvious failure modes, not a diary of one
  implementation.
- Replace an outdated rule where it lives instead of adding a contradictory
  exception later in the file.
- Prefer guidance that explains non-obvious reasoning and helps future
  contributors choose the right approach. Do not repeat implementation details
  that are clear from the relevant code.
- Recheck commands, paths, and precedents whenever you rely on them. Documentation
  should be corrected in the same change that proves it stale.
