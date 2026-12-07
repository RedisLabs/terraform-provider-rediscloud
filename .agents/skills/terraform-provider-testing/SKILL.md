---
name: terraform-provider-testing
description: Select and verify tests for Redis Cloud Terraform provider features, bug fixes and migrations, including Go and Terraform unit tests, live acceptance CI and manual Terraform checks.
---

# Test Redis Cloud Terraform provider changes

1. Identify the candidate commit, the changed Terraform types and their affected callers. For a stack, compare each PR with its immediate parent. For a fix, reproduce the original trigger on the baseline and verify the candidate also preserves the nearest unaffected case.
2. Choose the checks that observe the changed contract. Go unit tests exercise mapping and retry decisions. Terraform unit tests exercise the provider through plans, state and API fixtures. Use the [unit-test writing guide](../write-terraform-unit-tests/SKILL.md) for case structure, fixtures and harness conventions.
3. Select live acceptance scenarios for behavior that depends on the deployed service. Use direct Terraform configurations in gitignored `playground/` for manual live verification. Record the account or environment type, provider revision and actual observations without including credentials or raw state.
4. For SDKv2 migrations, follow the [migration verification criteria](../migrate-to-plugin-framework/SKILL.md#verify-the-migration) and its [documented exceptions](../migrate-to-plugin-framework/SKILL.md#migration-exceptions). Use the [comparison reference](references/differential-testing.md) when a change affects persisted state, wire requests, ordering, or the next plan.

| Changed behavior | Discriminating test |
| --- | --- |
| Resource ownership, schema or state | Create with a pinned released provider that still owns this type through SDKv2. Reuse the same HCL inputs, state and provider source with the candidate's protocol-v5 mux. Assert the first refreshed plan is empty on unchanged config, and identity and meaningful attributes survive. Then exercise the changed operation and check the next plan converges. For intended differences, assert the exact address and planned action. |
| Data-source lookup | Provide multiple distinguishable results and verify the selected ID and fields. Exercise no match or ambiguity according to the old lookup contract. When an input can be unknown at plan time, inspect the planned output and assert the value resolves after apply. For ordering changes, return the same objects in two orders. |
| PATCH, shared mapper or ownership | Test omitted, explicit empty, null or zero when the field distinguishes them. Capture the serialized payload and ID after a targeted edit and a subsequent unrelated edit. Assert independently managed fields survive. If shared between Pro and Active-Active, use distinct IDs so a wrong endpoint is observable. |
| Async create, update or delete | Script task completion followed by stale or incomplete GETs, then convergence. Count writes and check state identity. When the diff touches retries, simulate a lost write response and check recovery against the endpoint's idempotency semantics. Test terminal errors or timeout if the waiter changed. |
| Replacement, import or activation | Inspect the plan's affected addresses, dependent resources and replacement prerequisites. If partial reads occur during activation, exercise that lifecycle phase with unchanged config. For import changes, import a disposable resource with the old public ID format and check refresh and the next plan. A destructive replacement can be verified at plan time. |

## Author and reviewer responsibilities

- **Author.** Update coverage and run the relevant automated tests locally before pushing. Perform manual live checks against the affected behavior. Use controlled automated fixtures for transient omissions, persistent omissions and permission errors. When retrying a mutation with an uncertain outcome, assert the exact write count, resulting identity and recovery behavior against the endpoint's idempotency contract.
- **Reviewer.** Inspect the test inputs and assertions for the reported failure and nearby cases. Ask the author for missing coverage. Verify the selected tests ran and passed in CI for the reviewed revision. Focus independent execution on direct manual live checks in `playground/`, particularly SDKv2-to-Framework parity. Routine local repetition of the automated suites is unnecessary.
- **Evidence.** Cite the exact revision, the named automated tests and CI run, independent live observations, and any remaining gap. For a blocked live check, identify the missing prerequisite and coordinate with the environment owner.

## Reuse repository precedents

Choose a test that exists on the revision under review.

- An upgrade test uses two `resource.TestStep`s. Its first HCL fixture pins the released registry provider. The second uses the same provider source, unchanged inputs, candidate `ProtoV5ProviderFactories` and `plancheck.ExpectEmptyPlan()` before apply. Keep candidate factories scoped to the candidate step. Select the SDK version for the actual target.
- `TestUnitActiveActiveDatabaseVersion_UnrelatedChangeDoesNotUpgrade` exercises Terraform against the fake API. `TestDataSourceRedisCloudProSubscription_deferredRead` exercises an unknown lookup input. Reuse the harness that observes the contract in question.

Run from the provider checkout using its Go toolchain. For example, the following smoke test checks schema/model alignment for the Essentials subscription data source. Substitute a test that exercises the target behavior for the actual migration.

```sh
env -u TF_ACC go test -count=1 -v ./provider/essentialssubscription -run '^TestEssentialsSubscriptionDataSourceSchemaMatchesModel$'
```

For acceptance, discover the exact test names first. Where available, use `make testacc-check TEST_PATTERN='^ExactTestAccName$'` with the actual name. Otherwise use `go test -list` on the relevant package and inspect its output. Trace the selector for the PR's base branch at the reviewed revision. Feature PRs into `release/*` use [the smoke workflow](../../../.github/workflows/terraform_provider_pr.yml). Release PRs into `main` use [the broader release suites](../../../.github/workflows/terraform_provider_main.yml). Follow the matching job into [the shared acceptance workflow](../../../.github/workflows/testacc.yml) and check its gates, test pattern and prechecks. Before adding coverage, identify which workflow needs the test and whether its selectors already include it.

Use an authorized disposable test account for live acceptance and the repository's targeted `make testacc TEST_PATTERN='^ExactTestAccName$'` invocation when supported. Check fixture teardown on failure. Without a suitable account, finish the offline checks and look for existing CI evidence. For each claimed pass, verify that the named test actually ran and passed. A listed name, skipped test, green parent job, or matching pattern alone leaves execution unverified. Link the run and identify the tested revision, including the PR head represented by a CI merge commit.

## Report by feature

Return one compact row per Terraform type and behavior: expected outcome, test/command or CI run link, revision, observed outcome, and remaining gap. Mark each result **passed**, **failed**, or **unverified**. Describe confidence using the contracts actually exercised, their layers and the outstanding risk. On failure, include the smallest reproducer and the expected and actual plan, state or API call. If the environment blocked a test, name the exact pending test and prerequisite. Keep credentials, raw tfstate and plan files out of reports.
