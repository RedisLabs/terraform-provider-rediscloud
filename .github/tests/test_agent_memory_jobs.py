import re
import unittest
from pathlib import Path


class AgentMemoryJobsTest(unittest.TestCase):
    def test_each_agent_memory_acceptance_test_matches_one_pr_job(self):
        root = Path(__file__).resolve().parents[2]
        workflow = (root / ".github/workflows/terraform_provider_pr.yml").read_text()
        patterns = re.findall(r"test_pattern: '(\^TestAccResourceRedisCloudAgentMemory_[^']+)'", workflow)
        self.assertEqual(len(patterns), 2)
        for source in (root / "provider/agentmemory/tests/acceptance").glob("*_test.go"):
            for name in re.findall(r"^func (TestAccResourceRedisCloudAgentMemory_\w+)\(", source.read_text(), re.M):
                with self.subTest(name=name):
                    self.assertEqual(sum(bool(re.search(pattern, name)) for pattern in patterns), 1)
