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

## Verify test coverage in CI

1. During feature-PR preparation and review, check every added automated test by name against the actual commands, package filters and job conditions in [feature CI](../../../.github/workflows/terraform_provider_pr.yml) and [release CI](../../../.github/workflows/terraform_provider_main.yml). Identify which workflow selects each test. If neither selects it, fix the workflow before merging the feature PR.
2. Feature PRs into `release/*` run smoke and focused regression checks. Release PRs into `main` run the broader acceptance suite. For a migration, verify that release CI selects the component's acceptance tests. Follow each caller's `test_pattern` into the [acceptance workflow](../../../.github/workflows/testacc.yml) and check the named test against that pattern. For a local live run, use `make testacc` with the exact test name on a disposable account and check teardown after failure. See the [repository build and test commands](../../../AGENTS.md#build-and-test-commands).
3. Verify that the selected tests actually ran and passed on the reviewed revision. Link the job and record the head SHA, including when CI tested a synthetic merge commit. At feature review, record release-only execution as pending and verify it when release CI runs.

Report what was exercised, the observable result, and remaining gaps. For a failure include the smallest reproducer and the expected and actual plan, state or request. Keep credentials, raw plans and state out of reports.
