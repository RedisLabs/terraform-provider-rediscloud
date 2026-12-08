import hashlib
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


class PhaseSummaryTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.env = {
            "PRIVATE_OWNER": "private-owner",
            "PRIVATE_REPO": "accounts",
            "GITHUB_SERVER_URL": "https://github.example",
            "GITHUB_REPOSITORY": "org/provider",
            "GITHUB_RUN_ID": "81",
            "GITHUB_RUN_ATTEMPT": "1",
            "RUNNER_TEMP": str(self.root),
            "GITHUB_STEP_SUMMARY": str(self.root / "summary"),
            "GITHUB_OUTPUT": str(self.root / "output"),
            "TEST_PATTERN": "^TestAcc(Resource|DataSource)",
            "CREATE_RUN_ID": "21",
            "DELETE_RUN_ID": "22",
            "INVENTORY_OUTCOME": "skipped",
            "REDISCLOUD_SECRET_KEY": "fixture-sensitive-value",
        }

    def render(self, steps, **env):
        subprocess.run(
            [
                sys.executable,
                str(Path(__file__).with_name("acceptance_phase_summary.py")),
            ],
            env={**self.env, **env, "PHASE_STEPS": steps},
            check=True,
        )
        return (self.root / "summary").read_text()

    def test_first_failure_survives_failed_teardown(self):
        text = self.render(
            "Create|Provision|success\nTests|Run tests|failure\nSweep|Sweep|failure\nDelete|Delete account|failure"
        )
        self.assertIn("**First failed step** · Run tests", text)
        self.assertIn("| Sweep | failure |", text)
        self.assertIn("| Delete | failure |", text)
        self.assertIn(
            "[Provisioning run](https://github.example/private-owner/accounts/actions/runs/21)",
            text,
        )
        self.assertIn(
            "[Cleanup run](https://github.example/private-owner/accounts/actions/runs/22)",
            text,
        )
        self.assertNotIn(self.env["REDISCLOUD_SECRET_KEY"], text)
        self.assertNotIn(self.env["TEST_PATTERN"], text)
        self.assertEqual((self.root / "account-attempt.md").read_text(), text)
        digest = hashlib.sha256(self.env["TEST_PATTERN"].encode()).hexdigest()
        self.assertEqual(
            (self.root / "output").read_text(), f"artifact=account-attempt-{digest}\n"
        )

    def test_successful_tests_with_failing_cleanup(self):
        (self.root / "account-inventory.md").write_text("Database IDs: 456\n")
        text = self.render(
            "Tests|Run tests|success\nDelete|Mint token|success\nDelete|Wait for delete|failure",
            INVENTORY_OUTCOME="failure",
        )
        self.assertIn("| Tests | success |", text)
        self.assertIn("| Delete | failure |", text)
        self.assertIn("**First failed step** · Wait for delete", text)
        saved = (self.root / "account-attempt.md").read_text()
        self.assertIn("Database IDs: 456", saved)
        self.assertIn("Inventory did not complete", saved)

    def test_cancel_skip_and_partial_without_private_links(self):
        text = self.render(
            "Tests|Run tests|cancelled\nSweep|Sweep resources|\nDelete|Mint token|success\nDelete|Delete account|skipped",
            CREATE_RUN_ID="21/foo",
            DELETE_RUN_ID="２２",
        )
        self.assertIn("**First cancelled step** · Run tests", text)
        self.assertIn("| Sweep | skipped |", text)
        self.assertIn("| Delete | partially run |", text)
        self.assertNotIn("actions/runs", text)

    def test_retry_keeps_original_artifact(self):
        saved = self.root / "account-attempt.md"
        saved.write_text("original failure evidence")
        text = self.render(
            "Create|Provision|success\nDelete|Clean up|success", GITHUB_RUN_ATTEMPT="2"
        )
        self.assertIn(
            "[Original attempt](https://github.example/org/provider/actions/runs/81/attempts/1)",
            text,
        )
        self.assertIn("No failed or cancelled step", text)
        self.assertEqual(saved.read_text(), "original failure evidence")


if __name__ == "__main__":
    unittest.main()
