---
name: terraform-provider-release
description: Prepare, verify, and execute a stable release of RedisLabs/terraform-provider-rediscloud from release PR through manual version tag and Registry verification. Use when asked to prepare, carry out or resume an actual provider release.
---

# Release the Redis Cloud Terraform provider

Establish the requested scope (prepare, publish, or verify), the target stable version and the canonical repository. Read live state before changing anything. A request to prepare ends with the diff, PR target and outstanding gates. An execution request requires authorization for the specific repository, merge, tag and intended publication. Do the read-only work first.

### 1. Identify the release candidate

- Inspect the most recent stable release/tag, candidate `release/X.Y.Z` branch, its PR to `main`, and the changes since the previous release. Confirm the version against customer-visible behavior: minor for a new feature, patch for compatible internal work or fixes. Escalate a compatibility break for a version decision. Use the approved target, not the highest-looking branch or tag.
- If the candidate line does not exist, prepare it from the intended released baseline on `main`. Feature PRs target the release branch and use squash merge. List outstanding features, reviews and tests that actually block this version. If a matching release PR already exists, resume that PR.
- Check the dated top entry of `CHANGELOG.md` in the candidate, e.g. `## X.Y.Z (Month Day Year)`. Preview what `scripts/release-notes.sh` extracts in a checkout of that revision with the repository toolchain. It selects the first numbered entry regardless of tag. A wrong, empty or unreleased section must be corrected before tagging.

### 2. Validate and merge the release PR

1. Verify the base is `main`, the head is the intended `release/X.Y.Z` branch of the public repo, and the diff contains the intended release. The source-branch guard restricts PRs to main. Where an authorized PR still needs creating, show the base, head, diff and proposed PR first.
2. Read all reviews (including approval bodies), unresolved threads, manual verification and check runs. Feature-PR smoke coverage varies with draft, changed paths and labels. On the release PR require the broader `Terraform Provider Checks - main branch` CI and acceptance jobs to pass for the **latest PR revision**. Compare the tested PR revision with the current head, allowing GitHub’s synthetic PR merge ref. Include the Actions URL. A manual dispatch on a different ref, skipped acceptance suites or an old green run is insufficient.
3. For a failed job, identify the failing test and cause before proposing a fix or a scoped rerun; a new commit invalidates the prior gate. When ready, present the version, release diff, approved head SHA and checks. After merge authorization, use a **merge commit** and bind the operation to the reviewed head (e.g. `gh pr merge "$pr" --repo "$repo" --merge --match-head-commit "$reviewed_head"`). Do not bypass branch protection. If already merged, skip the merge and retrieve its result.

### 3. Pin and push the single release tag

Set `repo=RedisLabs/terraform-provider-rediscloud`, `pr` to the verified release PR number and `version` to the approved stable version without a leading v. In a checkout whose origin points to that repo, fetch the current main ref, then inspect:

```bash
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

Require a merged PR, the intended release branch/base and a merge SHA reachable on canonical main. Verify the final checks applying to the merge commit. The full suite already ran before merge. If main advanced, pin the intended merge SHA. An unsuccessful remote lookup is an unknown state. Only a **successful empty** remote lookup means the tag is absent. For an annotated remote tag use its peeled commit. Check a same-named local tag as well.

Show the repository, PR, exact merge SHA, tag and expected effect (public distribution). Obtain explicit approval for this exact tag push. Recheck identity and remote tag immediately before the push. When absent, create a lightweight tag on the specific commit. Reuse a matching local tag after verifying its peeled SHA.

```bash
git tag "$tag" "$merge_sha"  # only when the local tag is absent
```

For the authorized push of the verified local tag:

```bash
local_commit=$(git rev-parse --verify "refs/tags/$tag^{commit}") &&
  test -n "$merge_sha" && test "$local_commit" = "$merge_sha" &&
  git push origin "refs/tags/$tag:refs/tags/$tag"
```

A matching remote tag means resume verification. A conflicting tag, race or ambiguous push response means stop and re-read the remote. Never force, move or delete the tag to make a release pass.

### 4. Follow publication to the Registry

- Find the `release.yml` run triggered by the tag push, matching both tag and commit. Monitor it and link the run. It imports the configured GPG key inside Actions and runs GoReleaser through Nix. Each platform archive is covered by the signed SHA256SUMS manifest.
- Inspect `gh release view "$tag" --repo "$repo" --json tagName,isDraft,isPrerelease,assets,body,url`. Check published stable status, release notes, platform archives, checksum file and detached signature. Then check the requested version at `https://registry.terraform.io/providers/RedisLabs/rediscloud/<version>` or in the Registry versions API. Report the PR, tag/SHA, Actions run, GitHub release and Registry result. Pending indexing and confirmed availability are distinct states.
- If the workflow failed or published partial assets, inspect the failing job and already-published artifacts before proposing recovery. If indexing is delayed, report and recheck the same version. A published bad version needs a corrective release with a new version; do not overwrite it or manually create a duplicate GitHub release. Prepare any requested announcement after verifying availability.

See the [release process](../../../RELEASE_PROCESS.md), [release notes selector](../../../scripts/release-notes.sh) and [publishing workflow](../../../.github/workflows/release.yml) at the target revision.
