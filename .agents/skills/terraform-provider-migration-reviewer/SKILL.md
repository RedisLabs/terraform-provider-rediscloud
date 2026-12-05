---
name: terraform-provider-migration-reviewer
description: Review Redis Cloud Terraform provider SDKv2 to Plugin Framework migrations and stacked follow-up PRs. Check protocol-v5 schema and state compatibility, API lifecycle, repository Go and test patterns, and release-branch acceptance coverage. Use for provider migration reviews, re-reviews, and merge-readiness checks.
---

# Review Redis Cloud Terraform provider migrations

Use the PR's actual parent and the released SDKv2 contract as baselines. Follow the behavior through HCL, Terraform plan, API request, and refreshed state. Review findings and approval drafts are local deliverables. A GitHub review, push, or merge requires its own authorization.

## Establish the review scope

1. Read the provider checkout's `AGENTS.md` and `.agents/skills/migrate-to-plugin-framework/SKILL.md` when present. Use the [migration checks](references/migration-checks.md) for protocol-v5 exceptions and concrete probes. See [review evidence](references/review-evidence.md) for merged examples and maintainers' decisions.
2. Record the PR number, live base-branch tip, merge-base SHA, reviewed head SHA, and expected public resource and data-source names. Compare the merge base to the reviewed head and use the live base tip to check stack readiness. For a stack, review the delta against the immediate parent. Attribute shared bugs to the PR that introduces them and identify the affected descendants. Verify that each descendant actually calls the corrected path after inheriting a parent fix. Compare the SDKv2 predecessor and its tests even when the old code lives below several stack layers.
3. Read earlier reviews, including approval bodies, inline threads, and replies. Match each finding and test result to its commit. On re-review, verify the fixing diff and the regression assertion. Call out an unresolved blocker or a CI caveat even when an approval is present. For merge readiness, verify GitHub's overall review and merge state, required checks and threads, and the remaining parent-PR order.

## Check the migration and its code

- **Contract.** Compare the schemas exported by the actual protocol-v5 mux. Inspect attribute versus block placement, list versus set, nested fields, defaults, required and optional flags, validation, sensitivity, timeouts, replacement, import, and existing IDs. Check that each public name has exactly one provider owner. Verify `ConfigMode` where present. Require a real plan for changes in deferred reads, upgrade, or replacement.
- **State and mapping.** Trace omitted inputs, SDK `GetOk` zero values, nulls, unknowns, empty strings and collections, and missing API fields. Check all consumers of a shared mapper. Canonicalize computed lists with unspecified API order and preserve configured ordering and known planned values during apply. Verify refresh still exposes actual drift where Terraform owns the field. Keep existing numeric IDs and established `TODO(TF3.0)` markers for planned breaking cleanups.
- **API and ownership.** Compare endpoints, subscription kind, composite IDs, wire payloads, update behavior, task completion, readiness, and delete behavior. Check that omitted fields still leave settings owned by other resources untouched. After an acknowledged mutation, verify the returned state carries the real identity and only known values or typed nulls. If the write supplies the ID and the plan covers all other values, check that Create and Update leave the full refresh to Read. An immediate GET can mask drift or replace configured values with stale data. Accept prior state for an unknown computed value only when that mutation preserves it. For partial updates, verify a one-field edit sends only the changed field and any API-required companions. Exercise a failed post-write read when one is needed.
- **Missing managed resource.** Follow the target release's managed-resource policy in Read and in any required post-update read. For eventually consistent reads, test a transient omission, a persistent omission and a permission error. Verify the old ID survives a failed refresh, a returning object produces an empty plan and a read retry sends no extra write. Record an intentional change to SDKv2 behavior in the PR description and changelog.
- **Repository style.** Follow the nearest current resource-family package. Prefer the existing schema/model/Read or CRUD split and interface assertions where used. Reuse typed `tfsdk` models, helpers with matching semantics, and Go API constants. Name changed mapping helpers by domain and direction, such as `PricingFromAPI`. Convert typed slices using the appropriate whole-collection helper. Keep custom types where their shared shape and first consumer justify them. Each stack layer should work independently on its parent. Keep new extension points with their first consumer.
- **Evidence.** Run focused unit or fake-API regressions and any affected shared tests with the repository toolchain. For a resource migration, apply the last released SDKv2 implementation of that type, keep its registry source, state and inputs, and require an empty plan using candidate factories scoped to the upgrade step. Check import separately. Map each migrated component to its `TestAcc*` test, release-PR workflow pattern and job, and exact-head run. If coverage is absent, identify the precise test or workflow job to add in the migration PR. Record skipped live coverage separately from local tests.

## Deliver a review

Start with **Request changes**, **Evidence needed**, or **No blockers found** and identify the reviewed head and base. Use **Request changes** for a verified blocker. Use **Evidence needed** when a material contract or acceptance requirement is unverified.

- Lead with actionable findings in impact order. Give each a severity, a line on the reviewed diff, the smallest triggering configuration or API sequence, the user-visible consequence, and the assertion or change that would resolve it.
- Treat cross-target writes, lost ownership, destructive replacement, and ordinary upgrade failures as high-impact findings. Treat reproducible smaller contract regressions as blockers at the appropriate severity. Label code style suggestions as optional unless they violate a documented convention or have a concrete maintenance cost.
- Report **Verification** with executed tests, relevant CI runs, and remaining gaps. For a passing re-review, name the changed behavior and the evidence that resolved the prior finding. Use short English review drafts for GitHub and the user's language for chat.

For a review draft, use this model and omit empty sections.

```markdown
**Verdict** — <Request changes | Evidence needed | No blockers found>
**Reviewed** — <PR and head SHA> against <base branch and comparison SHA>

- **[P1] <observable problem>** — <file and line>. <Trigger and impact>. <Fix or regression assertion>.

**Verification** — <test and result>. <Acceptance job and exact run, or evidence gap>.
**Optional** — <non-blocking suggestion>.
```
