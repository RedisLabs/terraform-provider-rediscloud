# Differential and recovery testing

## Derive an observable failure from the diff

Identify the value that crosses the changed boundary and the first step at which a customer would observe a wrong result. Write a test for that step. For example, a mapper returning fields correctly for a single response can still produce a different plan on every refresh. Return the same objects in opposite orders, run two real reads, and compare the persisted list or dependent Terraform output. Select among two distinguishable records so an ignored filter cannot pass by accident.

For a shared helper, drive the public resource and data-source callers whose contracts differ. A computed CIDR list can require canonical order while a resource's configured list must preserve the practitioner's order. A mutation receipt or recovery test should also assert which endpoint and IDs were used. Choose different IDs for the current and proposed target.

Use fixed synthetic inputs and controllable fixture state. Match the real async task response shape for that endpoint with its SDK/client version. Reject unexpected operations, including unexpected writes, so a fake cannot make a passing test by silently accepting a wrong route. Confirm an ordinary successful sequence before injecting a failure. Use side-effect counters and a stable synthetic backend object ID as independent evidence.

## A/B with Terraform Core, a local backend, and a fake CAPI

Use this level when an assertion depends on protocol-v5 schema, prior state, plan actions, unknown values, or persistence after errors. The in-memory Go fake is useful for provider tests. A separate CLI provider process needs a reachable loopback HTTP fixture. An existing plugin-testing harness using real Terraform is also appropriate when it exposes the required state transition and wire calls.

1. In isolated checkouts, build the pinned released SDK provider and the candidate with separate binary directories. Keep their registry provider source identical. Use the repo's `make build` dev overrides or a local filesystem mirror. Inspect the two CLI configs and retain the tag/SHA and binary hashes. In the HCL fixture choose the actual public type and set the provider URL to the loopback fixture, using dummy credentials. Use a local state backend and native Terraform outputs to expose the relevant fields, omitting sensitive values. If initialization is needed, initialize from a local mirror or pinned release before switching to dev overrides. Ensure any external providers in the fixture are installed independently. Direct test writes only to the fake or an explicitly authorized disposable account.
2. Establish released behavior with synthetic backend state. Create and apply the fixture with the SDK version. Run an unchanged full plan once with the SDK as a control. Switch only the provider binary to the candidate while retaining exactly the same HCL inputs, Terraform state, and backend fixture state. Capture the first refreshed plan. To make parallel A/B runs independent, clone both the local state *and* the matching fake backend snapshot.
3. Make a meaningful user edit, inspect the precise resource actions and the API journal, apply a non-destructive change against the fake, then plan again. For an intended replacement, check both replacement order and dependent addresses. For an upgrade with unchanged HCL, inspect output changes, resource drift, identity, optional values and sensitive/unknown markers relevant to the diff. An empty action plan alone cannot prove those properties.

For a prepared, initialized scratch fixture, point `sdk_cli` and `candidate_cli` at the respective CLI configurations, and `skill_dir` at this skill directory. Substitute the real resource address. Run commands sequentially so a failed command stops the scenario.

```sh
set -e
set -o pipefail
umask 077
TF_CLI_CONFIG_FILE="$sdk_cli" terraform plan -input=false -out=seed.tfplan
TF_CLI_CONFIG_FILE="$sdk_cli" terraform apply -input=false seed.tfplan
TF_CLI_CONFIG_FILE="$sdk_cli" terraform plan -input=false -out=sdk.tfplan
TF_CLI_CONFIG_FILE="$candidate_cli" terraform plan -input=false -out=candidate.tfplan
TF_CLI_CONFIG_FILE="$sdk_cli" terraform show -json sdk.tfplan |
  python3 "$skill_dir/scripts/assert_plan_actions.py" --expect "$address" no-op
TF_CLI_CONFIG_FILE="$candidate_cli" terraform show -json candidate.tfplan |
  python3 "$skill_dir/scripts/assert_plan_actions.py" --expect "$address" no-op
```

The helper checks exact action order for each expected address and rejects additional resource actions. Use repeated `--expect ADDRESS ACTIONS` for dependents, passing `delete,create` or `create,delete` for replacements. An expected address must appear in the plan. For data sources resolved during planning, inspect their fields in planned values or a fixture output when Core omits the address from resource changes. Separately inspect output changes, sensitive/unknown metadata, and relevant state fields locally. For an unchanged full plan, `terraform plan -detailed-exitcode` should return 0 (2 denotes a diff, 1 an error). The helper does not determine overall plan emptiness. Use field-level predicates for moves/imports or deposed instances. Keep raw plans and state private.

## Stress the changed boundary

| Risk suggested by the diff | Fault or sequence | Expected observations |
| --- | --- | --- |
| Async resource mutation | Fail before the request, after the server writes but before the reply, during task polling, or on the final refresh. Target the phases where the code changed. | Count backend writes, inspect persisted identity/diagnostic in Terraform, remove the fault, run the next plan or apply on the *same* state and backend. Confirm adoption, cleanup, or an explicit recovery path. A duplicated resource or second delete is observable. |
| Unrelated edit replays a stale value | Configure field A, allow another owner to change it upstream, then change B. Run a second refresh. | Capture the serialized PATCH including omitted/null/empty distinctions. Verify B changed, A retained its external value where the contract requires it, and the next plan converges. |
| Empty, sensitive or unknown values | Exercise omitted and explicitly empty configuration, then a value unknown during planning. For write-only or redacted fields, configure a synthetic secret and return an omitted, null, or masked value on refresh as the endpoint does. | Compare known/null/unknown and sensitivity flags at the affected path, a following plan, and the outbound mutation count. Assert expected retention or omission for the exact schema contract. Only log whether assertions matched. |
| Ordering or lookup scope | Return two valid matches, no match, and where relevant the same members in reversed API order. Repeat with the most similar sibling resource or region. | Assert diagnostics or the exact identity, list order and endpoint appropriate for this Terraform type. Compare two successive reads through the actual caller. |

If the test fails, establish whether a released implementation also fails before attributing a regression. If the fake diverges from the published or observed API protocol, correct the fixture and rerun both variants. A higher-confidence verdict identifies the state transition, the genuine Terraform or provider path exercised, the adverse input, and the specific remaining live-service risk.
