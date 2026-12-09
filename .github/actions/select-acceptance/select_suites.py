import json
import os
import subprocess
from fnmatch import fnmatchcase
from pathlib import PurePosixPath

ESSENTIALS = {"essentials"}
ACTIVE_ACTIVE = {"aa", "block-public-endpoints", "private-link"}
# These suites create Pro subscriptions or databases as prerequisites.
PRO = {"pro", "agent-memory", "acl", "misc", "block-public-endpoints", "private-link"}
ALL = ESSENTIALS | ACTIVE_ACTIVE | PRO

# The Pro resource and helper files export functions used by other families.
# Only its fixtures, tests and dedicated data sources can be narrowed safely.
RULES = (
    (ESSENTIALS, (
        "provider/essentials/*", "provider/essentialsplan/*", "provider/essentialssubscription/*",
        "provider/*rediscloud_essentials_*.go", "provider/essentials_database_wait_test.go",
    )),
    (ACTIVE_ACTIVE, (
        "provider/activeactive/*", "provider/*rediscloud_active_active_database*.go",
        "provider/*rediscloud_active_active_subscription.go",
        "provider/*rediscloud_active_active_subscription_test.go",
        "provider/*rediscloud_active_active_subscription_regions*.go",
    )),
    (PRO, (
        "provider/pro/testdata/*", "provider/pro/*_test.go", "provider/pro/datasource*.go",
        "provider/*rediscloud_pro_database*.go", "provider/*rediscloud_pro_subscription*.go",
    )),
    ({"agent-memory"}, ("provider/agentmemory/*",)),
    ({"private-link"}, ("provider/privatelink/*", "provider/*rediscloud_*private_link*.go")),
    ({"acl", "misc"}, ("provider/aclrole/*", "provider/aclrule/*", "provider/*rediscloud_acl_rule*.go",
                       "provider/*rediscloud_acl_role*.go")),
    ({"misc"}, ("provider/psc/*", "provider/resource_rediscloud_private_service_connect.go",
                "provider/rediscloud_private_service_connect_test.go")),
)

DOC_FILES = {"AGENTS.md", "CHANGELOG.md", "GLOSSARY.md", "README.md", "RELEASE_PROCESS.md"}


def matches(path, pattern):
    if pattern.endswith("/*"):
        return path.startswith(pattern[:-1])
    target = PurePosixPath(path)
    rule = PurePosixPath(pattern)
    return target.parent == rule.parent and fnmatchcase(target.name, rule.name)


def select_groups(paths):
    groups = set()
    for path in paths:
        if path in DOC_FILES or fnmatchcase(path, "docs/*.md"):
            continue
        for suites, patterns in RULES:
            if any(matches(path, pattern) for pattern in patterns):
                groups.update(suites)
                break
        else:
            return ALL
    return groups


def changed_paths():
    # The PR checkout is GitHub's test merge. Its first parent is the exact base
    # tested by CI. A rename contributes both paths, including across families.
    files = subprocess.check_output(
        ["git", "diff", "--name-only", "--no-renames", "-z", "HEAD^1", "HEAD", "--"]
    )
    return [os.fsdecode(path) for path in files.split(b"\0") if path]


if __name__ == "__main__":
    groups = ALL if os.environ["GITHUB_EVENT_NAME"] == "workflow_dispatch" else select_groups(changed_paths())
    print("groups=" + json.dumps(sorted(groups)))
