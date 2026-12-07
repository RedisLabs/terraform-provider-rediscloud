---
name: terraform-provider-migration-reviewer
description: Review Redis Cloud Terraform provider SDKv2 to Plugin Framework migrations and stacked follow-up PRs. Check protocol-v5 schema and state compatibility, API lifecycle, repository Go and test patterns, and release-branch acceptance coverage. Use for provider migration reviews, guided walkthroughs, re-reviews, and merge-readiness checks.
---

# Review Redis Cloud Terraform provider migrations

Use the PR's actual parent and the released SDKv2 contract as baselines. Follow the behavior through HCL, Terraform plan, API request, and refreshed state. Review findings and approval drafts are local deliverables. A GitHub review, push, or merge requires its own authorization.

## Review in order

1. Record the PR head, base branch, current base tip and merge base. Read the
   cumulative diff from that merge base. For a stack, use the immediate parent
   and locate the released SDKv2 implementation and its tests. Trace a shared
   finding to the layer that introduced it and its callers in affected children.
2. Read previous review summaries, approvals, inline comments and replies.
   Identify which concerns, required checks and parent PRs still affect readiness.
3. Trace HCL through the schema, plan, wire request and refreshed state. Check
   [protocol-v5 schema](../migrate-to-plugin-framework/SKILL.md#preserve-the-protocol-v5-schema),
   [registration](../migrate-to-plugin-framework/SKILL.md#place-and-register-the-implementation),
   [state mapping](../migrate-to-plugin-framework/SKILL.md#map-values-without-changing-state-semantics)
   and any [migration exception](../migrate-to-plugin-framework/SKILL.md#migration-exceptions).
   Follow each changed helper through its consumers.
   Where the behaviour is clear but its correctness depends on an obscure
   invariant, ask the author to clarify it. Request a refactor, a comment that
   explains the reason, or both as needed. Follow the repository's
   [implementation comment guidance](../../../AGENTS.md#implementation-comments).
4. Inspect the following two areas on the reviewed revision.

- **API and ownership.** Trace endpoints, payloads and composite IDs through mutation, readiness and refresh. Verify confirmed identity, preservation of known planned values and partial updates against the [resource lifecycle requirements](../migrate-to-plugin-framework/SKILL.md#preserve-framework-resource-lifecycle-behaviour).
- **Evidence.** Run focused unit or fake-API regressions and any affected shared tests with the repository toolchain. For a resource migration, apply the last released SDKv2 implementation of that type, keep its registry source, state and inputs, and require an empty plan using candidate factories scoped to the upgrade step. Check import separately. Map each migrated component to its `TestAcc*` test, release-PR workflow pattern and job, and exact-head run. If coverage is absent, identify the precise test or workflow job to add in the migration PR. Record skipped live coverage separately from local tests.

5. Compare old and new assertions with the [migration test requirements](../migrate-to-plugin-framework/SKILL.md#update-tests-with-the-migration)
   and [unit-test guidance](../write-terraform-unit-tests/SKILL.md#prove-the-intended-behaviour).
   Verify [migration parity](../migrate-to-plugin-framework/SKILL.md#verify-the-migration)
   and report any missing evidence.

## Re-review after fixes

1. Open the fixing commit linked in each original thread. Trace the reported
   case through that commit and check the regression assertion when applicable.
   Record any concern the fix leaves open.
2. Inspect the complete diff from the merge base with the actual PR target to
   the final head. Check interactions between the fixes and earlier changes,
   including any assumptions a later commit invalidated.
3. Verify [CI coverage](../terraform-provider-testing/SKILL.md#verify-acceptance-coverage-in-ci)
   for that final revision. Link the run and state any missing job or test.
   Use the [reviewer testing responsibilities](../terraform-provider-testing/SKILL.md#author-and-reviewer-responsibilities)
   for independent manual live checks.

## Guided walkthrough

For a walkthrough, take one review step at a time and show the evidence for
that step before moving on. Use the same checklist and requirements as above.

- Track reviewed files or hunks against the head SHA. When it changes, revisit
  modified hunks and the callers whose behaviour depends on them.
- Keep the SDKv2 implementation beside the new files. Match each responsibility
  across the split, following the schema, model, API call and resulting state.
- Map each original test to its replacement. Open the actual fixtures and
  compare bound inputs, step order and assertions. Identify which cases were
  renamed, which assertions disappeared and what the new tests add.
- For a disputed finding, show the configuration, code path and observable
  result. If the expected API contract is uncertain, pose the remaining question
  to its owner and identify the evidence that would settle it.

## Report findings

Identify the base and head, then give a verdict: **Request changes** for a
demonstrated blocker, **Evidence needed** for a material unverified contract, or
**No blockers found**. List findings in impact order. For each, give the diff
location, triggering configuration or API sequence, user-visible effect, and the
change or assertion that would resolve it. Mark optional suggestions separately.

Summarize verification and remaining gaps. For a merge-readiness request,
include outstanding reviews, threads, required checks and stack dependencies.
