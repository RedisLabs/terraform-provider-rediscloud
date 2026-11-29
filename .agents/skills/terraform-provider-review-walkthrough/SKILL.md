---
name: terraform-provider-review-walkthrough
description: Walk through a Redis Cloud provider migration from CI selection to schema, API behavior and test parity. Use when asked to walk through a migration as the maintainers do, coach a reviewer, or retrace a contested finding from SDKv2 code to Framework behavior.
---

# Walk a provider migration step by step

Work on the actual PR head. For a stack, open its immediate parent and find the SDKv2 implementation that supplied the original behavior. Keep a checklist of reviewed files or hunks keyed to the commit. Reopen changed hunks on the next pass. Use the [migration review checklist](../terraform-provider-migration-reviewer/SKILL.md) for broader merge-readiness checks.

## Clear the small changes first

- Start at the workflow diff. On the PR branch search test declarations using the resource stem and its spelling in Go. Compare matches to the CI selector and inspect the jobs that actually ran. A new test name in YAML alone establishes neither coverage nor a pass.
- Verify removal from the SDK registry and addition to the Framework registry under the same public name. Check the family folder and the naming of resource, model, CRUD and test files against a neighboring migration.
- Read the changelog as a customer upgrading several releases at once. Match the entry to a concrete change in configuration, state or observed behavior. A migration that changes how Read treats an absent object deserves a precise description.

## Put the deleted and added code side by side

Keep the deleted SDK resource open in one pane. In the other, move from the new resource and schema to the model and then CRUD. Compare responsibilities across the file split. In the ACL Rule example, map ID, name, rule and timeouts individually. Verify import support, client injection and the explicit computed ID that replaces the SDK’s implicit ID. Check how the ID survives an update when initially unknown in the plan.

Compare timeouts per operation. Follow both the declared override and the fallback to the context passed into the API or waiter. Consolidating three identical defaults can preserve the ACL contract. Database update timeouts may have a distinct operational justification.

## Trace Read first, then each mutation

1. **Read.** Follow state ID → client → API result → model → response state. Open unfamiliar helpers. Check what triggers retry, which errors surface immediately, and which deadline ends the loop. A temporary list omission and an authorization failure call for different outcomes.
2. **Create.** Write down what is known after each step: planned attributes, returned ID, readiness result and any subsequent GET. Ask what Terraform would record if creation succeeded but the waiter failed, or if the GET returned older values. For ACL Rule, retain the acknowledged ID and preserve known planned values. Check server-computed values and documented normalization separately before generalizing the fix.
3. **Waiters.** Distinguish the initial delay, interval between requests and total operation deadline. Read the pinned helper implementation before interpreting a zero poll interval. Ask for a focused timing probe when defaults are ambiguous. Keep a resource-specific waiter near its caller until a second consumer needs the same semantics.
4. **Update.** Trace two independent edits through the serialized request. For a rename-only ACL update, check whether the rule field is omitted. For a rule-only update, inspect whether name is sent. Check the Cloud API contract for required companions and the Go client’s encoding of omitted, empty and null fields. Legacy code sending both fields is a reason to investigate. Capture the request in a regression test before recommending the change.
5. **Delete and import.** Follow the wait for disappearance through retryable and terminal errors. Verify Framework state behavior on successful deletion and preservation on failure. Compare the imported ID with the previously released resource.

## Finish with test parity and actionable findings

Map each old test to the new test, fixture, input variables, step sequence and assertions. When inline HCL becomes a file, inspect its contents and variable binding. Separate a renamed test, a lost assertion and newly added coverage. Report the smallest counterexample, its effect on the user and the evidence or regression assertion that would resolve it. Distinguish a question for the API owner from a demonstrated defect.

For public examples, compare the [protocol-v5 deferred-read fix](https://github.com/RedisLabs/terraform-provider-rediscloud/pull/1114) with the [implementation guide](../migrate-to-plugin-framework/SKILL.md).
