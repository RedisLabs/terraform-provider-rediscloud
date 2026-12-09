import re
import unittest
from pathlib import Path

from select_suites import ALL, select_groups


class SelectSuitesTest(unittest.TestCase):
    def test_families_and_dependencies(self):
        cases = {
            "provider/resource_rediscloud_essentials_database.go": {"essentials"},
            "provider/essentialssubscription/testdata/datasource/basic.tf": {"essentials"},
            "provider/resource_rediscloud_active_active_subscription_regions.go":
                {"aa", "private-link", "block-public-endpoints"},
            "provider/pro/testdata/database.tf":
                {"pro", "agent-memory", "acl", "misc", "block-public-endpoints", "private-link"},
            "provider/rediscloud_active_active_private_link_test.go": {"private-link"},
            "provider/agentmemory/tests/acceptance/testdata/store.tf": {"agent-memory"},
            "provider/aclrole/datasource_acl_role.go": {"acl", "misc"},
            "provider/rediscloud_private_service_connect_test.go": {"misc"},
        }
        for path, expected in cases.items():
            with self.subTest(path=path):
                self.assertEqual(select_groups([path]), expected)

    def test_mixed_families_and_docs(self):
        self.assertEqual(select_groups(["README.md", "docs/resources/agent_memory.md"]), set())
        self.assertEqual(select_groups([
            "docs/resources/agent_memory.md",
            "provider/essentials/testdata/deleted.tf",
            "provider/agentmemory/testdata/added.tf",
        ]), {"essentials", "agent-memory"})

    def test_shared_and_unclassified_changes_select_every_group(self):
        for path in (
            "provider/pro/resource_rediscloud_pro_database.go",
            "provider/pro/flatten.go",
            "provider/testhelpers/config.go",
            "provider/sdk_provider.go",
            "provider/new_family/resource.go",
            ".github/workflows/testacc.yml",
            "go.mod",
        ):
            with self.subTest(path=path):
                self.assertEqual(select_groups(["provider/aclrule/rule.go", path]), ALL)

    def test_every_workflow_group_is_reachable(self):
        workflow = Path(__file__).resolve().parents[2] / "workflows/terraform_provider_pr.yml"
        groups = re.findall(r"if: contains\(fromJSON\(needs\.detect-changes\.outputs\.groups.*?, '([\w-]+)'\)",
                            workflow.read_text())
        self.assertEqual(set(groups), ALL)

    def test_each_agent_memory_acceptance_test_matches_one_pr_job(self):
        root = Path(__file__).resolve().parents[3]
        workflow = (root / ".github/workflows/terraform_provider_pr.yml").read_text()
        patterns = re.findall(r"test_pattern: '(\^TestAccResourceRedisCloudAgentMemory_[^']+)'", workflow)
        self.assertEqual(len(patterns), 2)
        for source in (root / "provider/agentmemory/tests/acceptance").glob("*_test.go"):
            for name in re.findall(r"^func (TestAccResourceRedisCloudAgentMemory_\w+)\(", source.read_text(), re.M):
                with self.subTest(name=name):
                    self.assertEqual(sum(bool(re.search(pattern, name)) for pattern in patterns), 1)
