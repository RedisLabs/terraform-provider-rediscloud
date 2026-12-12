# Differential and recovery testing

## Derive an observable failure from the diff

Identify the value that crosses the changed boundary and the first step at which a customer would observe a wrong result. Write a test for that step. For example, a mapper returning fields correctly for a single response can still produce a different plan on every refresh. Return the same objects in opposite orders, run two real reads, and compare the persisted list or dependent Terraform output. Select among two distinguishable records so an ignored filter cannot pass by accident.

For a shared helper, drive the public resource and data-source callers whose contracts differ. A computed CIDR list can require canonical order while a resource's configured list must preserve the practitioner's order. A mutation receipt or recovery test should also assert which endpoint and IDs were used. Choose different IDs for the current and proposed target.

Use fixed synthetic inputs and controllable fixture state. Match the real async task response shape for that endpoint with its SDK/client version. Reject unexpected operations, including unexpected writes, so a fake cannot make a passing test by silently accepting a wrong route. Confirm an ordinary successful sequence before injecting a failure. Use side-effect counters and a stable synthetic backend object ID as independent evidence.

## Compare live Terraform results

1. Create a fixture under gitignored `playground/` for an authorized disposable account. Pin the Terraform CLI and registry provider source. Use the [repository's development override setup](../../../../AGENTS.md#build-and-test-commands) to select a local build. Run the same configuration and inputs from the same directory and backend for each revision.
2. Apply the fixture with the baseline provider. Inspect the affected addresses and outputs with `terraform show -json`, and check the baseline plan. Record the baseline version and candidate SHA. Keep local state and plan snapshots private, since their JSON can contain unredacted sensitive values.
3. Switch the provider binary. Run `terraform plan -detailed-exitcode -out=candidate.tfplan` and inspect `terraform show -json candidate.tfplan` with the candidate. Exit code 0 means no changes, 2 means there is a diff, and 1 means an error. Compare the actual values read during refresh with the baseline state, alongside planned values, affected addresses, actions and outputs. Inspect ID, null/empty, unknown markers and meaningful order as applicable. If a saved plan needs to be applied to inspect persisted state, review its actions before applying it. For migrations, use the [migration parity requirements](../../migrate-to-plugin-framework/SKILL.md#verify-the-migration).
4. For an intended fix or feature, exercise the user-visible edit and check that the next plan converges. Check any replacement order and dependent addresses at plan time. After a disposable live check, destroy the fixture and verify cleanup even if an intermediate assertion failed.

If the service or account blocks a check, investigate with its owner and report the exact missing observation and prerequisite. Live acceptance jobs may share that dependency. Source inspection and simulated API responses can explain a failure but cannot establish deployed behavior.

## Controlled cases for automated tests

When the diff changes these boundaries, use the [Terraform unit-test guide](../../write-terraform-unit-tests/SKILL.md) for fixture and harness conventions.

| Risk suggested by the diff | Fault or sequence | Expected observations |
| --- | --- | --- |
| Async resource mutation | Fail before the request, after the server writes but before the reply, during task polling, or on the final refresh. Target the phases where the code changed. | Count backend writes, inspect persisted identity/diagnostic in Terraform, remove the fault, run the next plan or apply on the *same* state and backend. Confirm adoption, cleanup, or an explicit recovery path. A duplicated resource or second delete is observable. |
| Unrelated edit replays a stale value | Configure field A, allow another owner to change it upstream, then change B. Run a second refresh. | Capture the serialized PATCH including omitted/null/empty distinctions. Verify B changed, A retained its external value where the contract requires it, and the next plan converges. |
| Empty, sensitive or unknown values | Exercise omitted and explicitly empty configuration, then a value unknown during planning. For write-only or redacted fields, configure a synthetic secret and return an omitted, null, or masked value on refresh as the endpoint does. | Compare known/null/unknown and sensitivity flags at the affected path, a following plan, and the outbound mutation count. Assert expected retention or omission for the exact schema contract. Only log whether assertions matched. |
| Ordering or lookup scope | Return two valid matches, no match, and where relevant the same members in reversed API order. Repeat with the most similar sibling resource or region. | Assert diagnostics or the exact identity, list order and endpoint appropriate for this Terraform type. Compare two successive reads through the actual caller. |

If the test fails, establish whether a released implementation also fails before attributing a regression. If the fake diverges from the published or observed API protocol, correct the fixture and rerun both variants. A higher-confidence verdict identifies the state transition, the genuine Terraform or provider path exercised, the adverse input, and the specific remaining live-service risk.
