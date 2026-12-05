---
name: test-tf-migration-feature
description: Build and run targeted regression tests for individual Redis Cloud Terraform provider features migrated from SDKv2 to Plugin Framework. Use when asked to test a migration PR, resource, data source or stack, validate upgrade from existing state, or improve confidence in acceptance coverage.
---

# Test a Terraform provider migration

Produce evidence for each migrated public resource or data source and each materially changed behavior. Use a PR, ref, worktree or Terraform type supplied by the user. With a current diff, infer the targets from registration changes and callers. For a stack, compare each layer with its immediate parent and use the last released SDKv2 implementation of each type as its compatibility baseline. Reuse one fixture across layers where appropriate and exercise each distinct caller.

## Choose and run the tests

1. Read the target checkout's `AGENTS.md`, migration guidance, old implementation, candidate and nearby tests. Record the candidate SHA and any local edits, the released baseline version, and the intended exception if the ticket changes behavior on purpose.
2. For each target, write down the contract as a concrete input, operation and expected observable result. Include the ordinary configured case and the highest-impact behavior that the diff could break. Follow shared mappers to other affected consumers. A single test can cover multiple rows if it asserts each outcome.
3. Run the closest existing tests and inspect their assertions. Derive an additional scenario wherever a changed behavior could break while those assertions stay green. Construct a fixture, run the scenario, and inspect its result before assigning a verdict. Use a temporary checkout or a Go test overlay for test-only requests. Keep durable regression tests in the migration package when edits are requested. If the environment blocks the live test, exercise the same contract locally as far as possible and record the remaining boundary.
4. Compare baseline and candidate with the same fixture. A failure only on the candidate identifies a regression. A failure on both identifies an inherited defect when the fixture models the supported contract. For an intentional fix, verify that the old revision reproduces the bug and that the candidate handles both the original trigger and the nearest unaffected case. If an old binary or a faithful fixture is unavailable, qualify the attribution.
5. Read [differential and recovery testing](references/differential-testing.md) when a diff changes persisted state, a wire payload, read ordering, retries, or the plan. Use its Terraform CLI recipe and fault-injection cases for an end-to-end check with a local fake CAPI. When testing a stack, repeat the failing or corrected scenario at each affected child's exact SHA through its actual caller. Record the owner of the original defect and the descendants where it still reproduces.
6. Choose the cheapest layer that observes the failure. Use Go tests for typed mapping, the in-memory fake API for request and retry behavior, and Terraform plan checks for Core's diff, deferred reads and replacement decisions. Keep at least one component-specific acceptance path mapped to release-PR CI. Use live runs for behavior that depends on the real service.

| Changed behavior | Discriminating test |
| --- | --- |
| Resource ownership, schema or state | Create with a pinned released provider that still owns this type through SDKv2. Reuse the same HCL inputs, state and provider source with the candidate's protocol-v5 mux. Assert the first refreshed plan is empty on unchanged config, and identity and meaningful attributes survive. Then exercise the changed operation and check the next plan converges. For intended differences, assert the exact address and planned action. |
| Data-source lookup | Provide multiple distinguishable results and verify the selected ID and fields. Exercise no match or ambiguity according to the old lookup contract. When an input can be unknown at plan time, inspect the planned output and assert the value resolves after apply. For ordering changes, return the same objects in two orders. |
| PATCH, shared mapper or ownership | Test omitted, explicit empty, null or zero when the field distinguishes them. Capture the serialized payload and ID after a targeted edit and a subsequent unrelated edit. Assert independently managed fields survive. If shared between Pro and Active-Active, use distinct IDs so a wrong endpoint is observable. |
| Async create, update or delete | Script task completion followed by stale or incomplete GETs, then convergence. Count writes and check state identity. When the diff touches retries, simulate a lost write response and check recovery against the endpoint's idempotency semantics. Test terminal errors or timeout if the waiter changed. |
| Replacement, import or activation | Inspect the plan's affected addresses, dependent resources and replacement prerequisites. If partial reads occur during activation, exercise that lifecycle phase with unchanged config. For import changes, import a disposable resource with the old public ID format and check refresh and the next plan. A destructive replacement can be verified at plan time. |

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
