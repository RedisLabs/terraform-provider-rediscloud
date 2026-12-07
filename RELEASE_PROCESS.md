# Release process

A stable release of `RedisLabs/terraform-provider-rediscloud` has two publication milestones. Pushing the version tag triggers a GitHub release, then the Terraform Registry indexes that release. Maintainers need permission to merge the release PR and push its tag. The signing key stays in GitHub Actions.

## Identify the release candidate

Confirm the previous stable version and the complete candidate diff. Choose a minor version for a new customer-visible feature, or a patch for compatible fixes and maintenance, including a behavior-preserving provider migration. A compatibility break requires an explicit major-version decision.

Feature PRs target the intended `release/X.Y.Z` branch and are squash-merged. If the branch does not exist, start it from the intended released baseline on `main`. Open or resume its PR to `main` in the canonical repository. Verify that its commits match the intended release scope. The [source-branch guard](.github/workflows/guard-source-branch.yml) checks the release branch name.

In the candidate checkout, confirm the first numbered entry in [CHANGELOG.md](CHANGELOG.md) has the approved version and date in a numbered heading such as `## X.Y.Z (Day Month Year)`. Preview the actual notes:

```sh
nix develop --command bash scripts/release-notes.sh
```

The [selector](scripts/release-notes.sh) takes the body of the first numbered section regardless of tag. Correct a wrong version, an unreleased heading, or missing notes before merging.

## Validate reviews and CI

Inventory the PRs included in the candidate by tracing the commits since the previous release to their merged PRs. Reconcile that list with the release diff so squash merges and changes brought in through a stack are accounted for. For every included PR and the release PR itself, read review bodies (including approvals), general comments, inline threads and subsequent replies, including comments posted around approval or merge.

For each unanswered or potentially unaddressed concern, inspect the candidate code and its tests. A resolved or outdated thread can still apply. Record the PR/thread link and the evidence for whether the fix reached the candidate. If the concern remains or the evidence is inconclusive, highlight it to the release owner and require an explicit manual check and greenlight before proceeding. Recheck new comments and replies before merging and again before tagging if there has been further activity.

Check the manual verification results. Require the [main-branch checks](.github/workflows/terraform_provider_main.yml) and the broader acceptance jobs to pass on the final release PR revision. Verify the build, lint, provider schema, Go unit tests and individual acceptance job results on the tested head (or GitHub's test merge for that head and base). Record the Actions run link. Investigate failures before rerunning the affected jobs. Recheck the gates when the candidate changes.

Feature PRs targeting `release/*` use the [smoke workflow](.github/workflows/terraform_provider_pr.yml). The draft state, changed files and `skip-tests` label affect which jobs run. Green smoke checks or a manual dispatch on a different revision do not establish release readiness.

## Merge the approved release PR

Confirm the approved version, source branch, base, reviewed head SHA and final CI results. Once authorized to merge, create a merge commit on `main`. Bind the operation to the reviewed revision so new commits get reviewed before merge. With `repo=RedisLabs/terraform-provider-rediscloud`, `pr` set to the release PR number and `reviewed_head` set to its approved SHA:

```sh
gh pr merge "$pr" --repo "$repo" --merge --match-head-commit "$reviewed_head"
```

Honor branch protection. If the PR has already merged, continue from its recorded merge commit.

## Tag the approved merge commit

Set `version` to the approved stable version without a leading `v`. Verify the checkout's `origin` is the canonical repository. Read the PR metadata and require a merged release PR from the expected branch into `main` with the approved head. Fetch main and check its relationship to that PR:

```sh
gh pr view "$pr" --repo "$repo" --json state,baseRefName,headRefName,headRefOid,mergeCommit,url
git remote get-url origin
git fetch origin refs/heads/main:refs/remotes/origin/main
merge_sha=$(gh pr view "$pr" --repo "$repo" --json mergeCommit --jq '.mergeCommit.oid')
git merge-base --is-ancestor "$merge_sha" origin/main
git show -s --format='%H %P %s' "$merge_sha"
git show "${merge_sha}:CHANGELOG.md" | head -30
tag="v${version}"
git ls-remote --tags origin "refs/tags/$tag" "refs/tags/$tag^{}"
```

Require the ancestry check to succeed, verify the merged changelog and inspect any checks configured for the merge commit. Acceptance runs on the release PR before merge. Keep the exact PR merge SHA even if `main` advances.

A successful empty remote lookup establishes that the tag is absent. For an existing annotated tag, compare its peeled commit; for a lightweight tag, compare the tag ref directly. If it matches, continue with publication verification. If it conflicts or lookup fails, investigate before proceeding.

Obtain authorization for the repository, exact tag and merge SHA before pushing. Recheck the remote tag immediately before the push. If the remote tag is absent and no same-named local tag exists, create a lightweight tag on the pinned commit:

```sh
git tag "$tag" "$merge_sha"
```

A matching local tag can be reused. Push only after verifying its target:

```sh
local_commit=$(git rev-parse --verify "refs/tags/$tag^{commit}") &&
  test -n "$merge_sha" && test "$local_commit" = "$merge_sha" &&
  git push origin "refs/tags/$tag:refs/tags/$tag"
```

After a conflicting or ambiguous push, reread the remote ref. Never force, move or delete a public version tag to retry publication.

## Verify publication and Registry availability

1. Follow the [release workflow](.github/workflows/release.yml) for the verified tag and commit. It uses the pinned Nix toolchain and runs `make release`. [GoReleaser](.goreleaser.yml) builds the platform archives, records their SHA-256 checksums and signs the checksum manifest with GPG.
2. Inspect the [GitHub release](https://github.com/RedisLabs/terraform-provider-rediscloud/releases) with `gh release view "$tag" --repo "$repo" --json tagName,isDraft,isPrerelease,assets,body,url`. Verify a published stable release, the expected notes, platform archives, checksum manifest and detached signature.
3. Check the exact version in the [Registry versions API](https://registry.terraform.io/v1/providers/RedisLabs/rediscloud/versions). Report the release PR, tag and merge SHA, Actions run, GitHub release and Registry result. While indexing is pending, recheck the same version.

If the workflow fails or assets are incomplete, inspect the failed step and any existing release assets before choosing recovery. A published bad version needs a corrective release with a new version. Avoid creating duplicate releases during a retry.

## Downstream providers

The next morning, Crossplane and Pulumi each open their own pull request to follow the release. See [downstream provider releases](docs/design/downstream-provider-releases.md).
