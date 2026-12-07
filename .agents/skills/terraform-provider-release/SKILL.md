---
name: terraform-provider-release
description: Answer release questions, assess readiness, or execute and verify a stable release of the Redis Cloud Terraform provider.
---

# Release the Redis Cloud Terraform provider

For questions, use the relevant section of the release procedure. For readiness or publication status, cite evidence for the requested version. A preparation request ends with the candidate diff and outstanding gates. Follow the authorized steps in order for execution.

1. [Identify the release candidate](../../../RELEASE_PROCESS.md#identify-the-release-candidate). Confirm the version, release branch, PR scope and extracted changelog notes.
2. [Validate reviews and CI](../../../RELEASE_PROCESS.md#validate-reviews-and-ci). Verify manual review and acceptance evidence for the final candidate revision.
3. [Merge the approved release PR](../../../RELEASE_PROCESS.md#merge-the-approved-release-pr). Bind the merge to the approved head and record the resulting commit on main.
4. [Tag the approved merge commit](../../../RELEASE_PROCESS.md#tag-the-approved-merge-commit). Verify the tag target and existing tags before the authorized push.
5. [Verify publication and Registry availability](../../../RELEASE_PROCESS.md#verify-publication-and-registry-availability). Check the tag workflow, published assets and exact version in the Registry.
