---
name: terraform-provider-testing
description: Select and verify tests for Redis Cloud Terraform provider features, bug fixes and migrations, including Go and Terraform unit tests, live acceptance CI and manual Terraform checks.
---

# Test Redis Cloud Terraform provider changes

1. Identify the candidate commit, the changed Terraform types and their affected callers. For a stack, compare each PR with its immediate parent. For a fix, reproduce the original trigger on the baseline and verify the candidate also preserves the nearest unaffected case.
2. Choose the checks that observe the changed contract. Go unit tests exercise mapping and retry decisions. Terraform unit tests exercise the provider through plans, state and API fixtures. Use the [unit-test writing guide](../write-terraform-unit-tests/SKILL.md) for case structure, fixtures and harness conventions.
3. Select live acceptance scenarios for behavior that depends on the deployed service. Use direct Terraform configurations in gitignored `playground/` for manual live verification. Record the account or environment type, provider revision and actual observations without including credentials or raw state.
4. For SDKv2 migrations, follow the [migration verification criteria](../migrate-to-plugin-framework/SKILL.md#verify-the-migration) and its [documented exceptions](../migrate-to-plugin-framework/SKILL.md#migration-exceptions). Use the [comparison reference](references/differential-testing.md) when a change affects persisted state, wire requests, ordering, or the next plan.

## Author and reviewer responsibilities

- **Author.** Update coverage and run the relevant automated tests locally before pushing. Perform manual live checks against the affected behavior. Use controlled automated fixtures for transient omissions, persistent omissions and permission errors. When retrying a mutation with an uncertain outcome, assert the exact write count, resulting identity and recovery behavior against the endpoint's idempotency contract.
- **Reviewer.** Inspect the test inputs and assertions for the reported failure and nearby cases. Ask the author for missing coverage. Verify the selected tests ran and passed in CI for the reviewed revision. Focus independent execution on direct manual live checks in `playground/`, particularly SDKv2-to-Framework parity. Routine local repetition of the automated suites is unnecessary.
- **Evidence.** Cite the exact revision, the named automated tests and CI run, independent live observations, and any remaining gap. For a blocked live check, identify the missing prerequisite and coordinate with the environment owner.

## Verify acceptance coverage in CI

1. Discover the exact acceptance test that exercises the changed component. Use `make testacc-check TEST_PATTERN='^ExactTestAccName$'` with the real test name to validate the selector. For a local live run, use `make testacc` with the same pattern on a disposable test account and check teardown after failure. See the [repository build and test commands](../../../AGENTS.md#build-and-test-commands).
2. Trace the selector for the PR base and reviewed revision. Feature PRs into `release/*` run the [smoke workflow](../../../.github/workflows/terraform_provider_pr.yml). Release PRs into `main` use the [release suites](../../../.github/workflows/terraform_provider_main.yml). Follow the job into the [acceptance workflow](../../../.github/workflows/testacc.yml) and inspect its gates, test pattern and prechecks. For a migration, ensure a component-specific acceptance test is selected by feature PR CI; include missing coverage in the migration.
3. Open the run and verify the named test actually ran and passed. A matching selector, skipped test, or green parent job alone leaves execution unverified. Link the job and identify the reviewed head SHA, including when CI tested a synthetic merge commit.

Report what was exercised, the observable result, and remaining gaps. For a failure include the smallest reproducer and the expected and actual plan, state or request. Keep credentials, raw plans and state out of reports.
