import contextlib
import io
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import wait


class DispatchWaitTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        gh = self.root / "gh"
        gh.write_text(
            "#!/bin/sh\n"
            'printf "%s\\n" "$*" >> "$FAKE_GH_CALLS"\n'
            'line=$(head -n 1 "$FAKE_GH_RESPONSES")\n'
            'tail -n +2 "$FAKE_GH_RESPONSES" > "$FAKE_GH_RESPONSES.next"\n'
            'mv "$FAKE_GH_RESPONSES.next" "$FAKE_GH_RESPONSES"\n'
            'if [ "$line" = error ]; then echo private-detail >&2; exit 1; fi\n'
            'case "$line" in HTTP*) echo "gh: private-detail ($line)" >&2; exit 1;; esac\n'
            'echo "$line"\n'
        )
        gh.chmod(0o755)
        self.responses = self.root / "responses"
        self.calls = self.root / "calls"
        self.clock = 0.0
        patchers = [
            patch.dict(
                os.environ,
                {
                    "PATH": str(self.root) + os.pathsep + os.environ["PATH"],
                    "FAKE_GH_RESPONSES": str(self.responses),
                    "FAKE_GH_CALLS": str(self.calls),
                },
            ),
            patch.object(wait.time, "monotonic", lambda: self.clock),
            patch.object(wait.time, "sleep", self.advance),
        ]
        for patcher in patchers:
            patcher.start()
            self.addCleanup(patcher.stop)

    def advance(self, seconds):
        self.clock += seconds

    def run_wait(self, *states, timeout=600):
        self.responses.write_text("\n".join(states) + "\n")
        wait.wait_for_run("owner/repo", "42", timeout=timeout)

    def assert_read_only(self, count):
        calls = self.calls.read_text().splitlines()
        self.assertEqual(len(calls), count)
        self.assertTrue(
            all(
                c.startswith("api --method GET repos/owner/repo/actions/runs/42 --jq ")
                for c in calls
            )
        )

    def test_recovers_from_poll_failure_then_waits_for_completion(self):
        with contextlib.redirect_stderr(io.StringIO()) as stderr:
            self.run_wait("error", "in_progress", "completed/success")
        self.assertEqual(stderr.getvalue(), "")
        self.assert_read_only(3)

    def test_server_error_polls_the_same_run_without_redispatch(self):
        self.run_wait("HTTP 500", "completed/success")
        self.assert_read_only(2)

    def test_persistent_server_error_preserves_run_id_and_http_status(self):
        with self.assertRaisesRegex(TimeoutError, r"run 42\. Last status: HTTP 502\.$"):
            self.run_wait("HTTP 502", "HTTP 502", timeout=10)
        self.assert_read_only(2)

    def test_expired_token_fails_immediately_without_exposing_body(self):
        with self.assertRaisesRegex(RuntimeError, r"run 42 \(HTTP 401\)\.$"):
            self.run_wait("HTTP 401")
        self.assert_read_only(1)

    def test_remote_failure_is_reported_with_id(self):
        with self.assertRaisesRegex(RuntimeError, "run 42 completed with failure"):
            self.run_wait("completed/failure")
        self.assert_read_only(1)

    def test_cancellation_is_failure(self):
        with self.assertRaisesRegex(RuntimeError, "run 42 completed with cancelled"):
            self.run_wait("completed/cancelled")
        self.assert_read_only(1)

    def test_errors_and_malformed_responses_expire_without_exposing_body(self):
        with self.assertRaisesRegex(
            TimeoutError, r"run 42\. Last status: unavailable\.$"
        ):
            self.run_wait("error", "private-detail", "error", timeout=12)
        self.assertEqual(self.clock, 12.0)
        self.assert_read_only(3)

    def test_missing_id_fails_before_any_github_request(self):
        with self.assertRaisesRegex(ValueError, "valid account workflow run ID"):
            wait.wait_for_run("owner/repo", "")
        self.assertFalse(self.calls.exists())


if __name__ == "__main__":
    unittest.main()
