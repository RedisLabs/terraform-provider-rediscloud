---
name: terraform-provider-release-qa
description: Answer questions about releasing the Redis Cloud Terraform provider, including version choice, CI gates, merge and tag identity, signing, and Terraform Registry visibility. Use for release Q&A and read-only readiness or publication checks.
---

# Redis Cloud provider release Q&A

Answer the question in the user's language. For a procedural question, explain the rule and link the relevant passage. For a specific version or “can we release now?”, read the actual PR, checks, tag, GitHub release and Registry as relevant. Give a verdict with the missing evidence or the exact run link. Keep Q&A read-only.

| Question | Answer |
|---|---|
| Patch or minor? | A customer-visible feature warrants a minor. A compatible bug fix, docs/test/dependency change, or SDKv2 → Framework migration preserving behavior is a patch. An incompatible change needs explicit compatibility and major-version review. Examine the combined release diff. Splitting migrations into small PRs makes state and behavior regressions easier to isolate. |
| Where do changes go? | Branch from the intended release line. Squash feature PRs into `release/X.Y.Z`. The release PR targets `main` from that branch and uses a merge commit. Read approval bodies and unresolved threads. |
| Why is CI green on one PR and pending on another? | Feature PRs to `release/*` run the smaller smoke workflow. Draft status, changed paths and `skip-tests` affect what actually runs. The release PR to `main` runs `make ci` and the broad acceptance suite. Verify the latest PR revision and individual jobs. A skipped smoke job or local test pass cannot certify a release. |
| Do we wait for acceptance tests after merge? | Acceptance must finish on the release PR before merge. After merge verify the resulting SHA and any checks configured for it, such as CodeQL. Do not wait for a second push-triggered acceptance run unless the workflows have since changed. |
| Does merging to main publish the provider? | The maintainer deliberately chooses the release PR’s final merge commit. Pushing the version tag `vX.Y.Z` on that commit triggers publication. A later tip of `main` can be a different commit. |
| Where do release notes come from? | The first numbered section in the tagged commit’s `CHANGELOG.md`. The extraction script does not match the section against the tag, so verify its version, date and body before publishing. |
| Who builds and signs? | A tag push triggers the repository’s `release` workflow. In pinned Nix it runs `make release`; GoReleaser builds platform archives, writes SHA-256 checksums, signs the checksum manifest with the configured GPG key, and publishes the GitHub release. Normal publication requires tag push access, not the signing key on a developer machine. |
| Is it available to customers yet? | Check the tag’s peeled commit, the matching Actions run, the published GitHub release with archives, checksums and signature, then the **exact version** in the Registry. Indexing is asynchronous. Report “GitHub published, Registry pending” if appropriate. A failed publish or indexing delay is not a reason to recreate or move a public tag. |

## Public references

Read the [release process](../../../RELEASE_PROCESS.md), [smoke workflow](../../../.github/workflows/terraform_provider_pr.yml), [release PR checks](../../../.github/workflows/terraform_provider_main.yml), [publication workflow](../../../.github/workflows/release.yml) and [signing configuration](../../../.goreleaser.yml) at the candidate revision. Verify customer availability in the [Terraform Registry](https://registry.terraform.io/providers/RedisLabs/rediscloud).

For a worked example, trace [release PR #1148](https://github.com/RedisLabs/terraform-provider-rediscloud/pull/1148) through its [publication run](https://github.com/RedisLabs/terraform-provider-rediscloud/actions/runs/41791615046) and [v2.20.0 release](https://github.com/RedisLabs/terraform-provider-rediscloud/releases/tag/v2.20.0). Use fresh evidence for a new candidate.
