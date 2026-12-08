import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).with_name("acceptance-account.sh").resolve()


class AccountPhaseTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.artifact = self.root / "artifact" / "credentials.json.age"
        self.artifact.parent.mkdir()
        self.data = dict(
            cloudUrl="https://cloud.invalid",
            accessKey="sample-id",
            secretKey="sample-value",
            token="sample-handle",
        )
        self.artifact.write_text(json.dumps(self.data))
        self.shim("age", 'cat "$RUNNER_TEMP/artifact/credentials.json.age"')
        self.shim(
            "make",
            """
test "$REDISCLOUD_SECRET_KEY" = sample-value || exit 1
case "$1" in
  testacc) exit 0 ;;
  sweep) test "$SWEEP_AGE_THRESHOLD" = 0s && exit 7 ;;
esac
exit 2
""",
        )
        self.inventory = self.root / "account-inventory.md"
        self.outputs = self.root / "outputs"

    def shim(self, name, body):
        path = self.root / name
        path.write_text("#!/bin/sh\n" + body + "\n")
        path.chmod(0o700)

    def phase(self, mode):
        return subprocess.run(
            ["bash", str(SCRIPT), mode],
            capture_output=True,
            text=True,
            env={
                "PATH": str(self.root) + os.pathsep + os.environ["PATH"],
                "RUNNER_TEMP": str(self.root),
                "GITHUB_OUTPUT": str(self.outputs),
            },
        )

    def test_passing_tests_and_failing_sweep(self):
        self.assertEqual(self.phase("handle").returncode, 0)
        self.assertEqual(self.phase("test").returncode, 0)
        self.assertEqual(self.phase("sweep").returncode, 7)
        self.assertEqual(self.outputs.read_text(), "token=sample-handle\n")

    def test_can_clean_up_when_test_account_keys_are_invalid(self):
        self.data["secretKey"] = "\n"
        self.artifact.write_text(json.dumps(self.data))
        self.assertEqual(self.phase("handle").returncode, 0)
        self.assertNotEqual(self.phase("test").returncode, 0)
        self.assertNotEqual(self.phase("inventory").returncode, 0)
        self.assertIn("Account inventory unavailable", self.inventory.read_text())
        self.assertNotIn("sample", self.inventory.read_text())

    def test_inventory_summary_excludes_mask_commands_and_credentials(self):
        self.shim(
            "python3", 'echo "No resources are visible in the queried collections."'
        )
        self.assertEqual(self.phase("inventory").returncode, 0)
        self.assertEqual(
            self.inventory.read_text(),
            "No resources are visible in the queried collections.\n",
        )
        self.assertFalse(self.outputs.exists())

    def test_rejects_multiline_output_token(self):
        self.data["token"] = "sample-handle\nextra=bad"
        self.artifact.write_text(json.dumps(self.data))
        self.assertNotEqual(self.phase("handle").returncode, 0)
        self.assertFalse(self.outputs.exists())


if __name__ == "__main__":
    unittest.main()
