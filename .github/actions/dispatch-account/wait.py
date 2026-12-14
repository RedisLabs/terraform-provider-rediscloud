"""Wait for a dispatched account workflow without issuing another dispatch."""

import os
import re
import subprocess
import sys
import time


def wait_for_run(repo, run_id, timeout=600):
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo):
        raise ValueError("Invalid account workflow repository.")
    if not re.fullmatch(r"[1-9][0-9]*", run_id):
        raise ValueError("Dispatch did not return a valid account workflow run ID.")

    deadline = time.monotonic() + timeout
    last_status = "unavailable"
    while (remaining := deadline - time.monotonic()) > 0:
        try:
            result = subprocess.run(
                [
                    "gh",
                    "api",
                    "--method",
                    "GET",
                    f"repos/{repo}/actions/runs/{run_id}",
                    "--jq",
                    'if .status == "completed" then "completed/" + (.conclusion // "") else .status end',
                ],
                capture_output=True,
                text=True,
                timeout=min(30, remaining),
            )
            state = result.stdout.strip() if result.returncode == 0 else ""
            http_error = re.search(r"\(HTTP ([0-9]{3})\)", result.stderr) if result.returncode else None
            if http_error and http_error[1] == "401":
                raise RuntimeError(f"Authentication failed while reading account workflow run {run_id} (HTTP 401).")
        except subprocess.TimeoutExpired:
            state = ""
            http_error = None
        if state == "completed/success":
            return
        if state.startswith("completed/"):
            conclusion = state.removeprefix("completed/")
            if conclusion not in {
                "failure",
                "cancelled",
                "timed_out",
                "action_required",
                "neutral",
                "skipped",
                "stale",
                "startup_failure",
            }:
                conclusion = "unrecognized conclusion"
            raise RuntimeError(
                f"Account workflow run {run_id} completed with {conclusion}."
            )
        last_status = (
            state
            if state in {"queued", "requested", "waiting", "pending", "in_progress"}
            else "unavailable"
        )
        if http_error:
            last_status = f"HTTP {http_error[1]}"
        time.sleep(max(0, min(5, deadline - time.monotonic())))
    raise TimeoutError(
        f"Timed out waiting for account workflow run {run_id}. Last status: {last_status}."
    )


if __name__ == "__main__":
    try:
        wait_for_run(os.environ["ACCOUNT_REPO"], os.environ["ACCOUNT_RUN_ID"])
    except (ValueError, RuntimeError, TimeoutError) as error:
        sys.exit(str(error))
