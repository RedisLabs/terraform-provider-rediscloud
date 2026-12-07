import io
import unittest
from collections import Counter
from contextlib import redirect_stdout
from datetime import datetime, timedelta, timezone
from pathlib import Path
from unittest.mock import patch

import account_reliability as history


START = datetime(2026, 11, 1, tzinfo=timezone.utc)
END = START + timedelta(days=30) - timedelta(seconds=1)


def step(name, result, started=True):
    started_at = "2026-11-01T00:00:00Z" if started else None
    return {"name": name, "conclusion": result, "started_at": started_at}


class AccountReliabilityTest(unittest.TestCase):
    def test_tracked_steps_exist_once_in_acceptance_workflow(self):
        workflow = Path(__file__).resolve().parents[1] / ".github/workflows/testacc.yml"
        steps = [line.strip() for line in workflow.read_text().splitlines()]
        for name in history.PHASE_STEPS:
            self.assertEqual(steps.count(f"- name: {name}"), 1, name)

    def test_first_attempt_of_each_phase(self):
        create = "Create ephemeral credentials"
        delete = "Delete ephemeral credentials"
        jobs = [
            {"steps": [step(create, "success"), step(delete, "failure")]},
            {"steps": [step(create, "failure"), step(delete, "skipped", False)]},
            {"steps": [step(create, "success"), step(delete, "cancelled")]},
            {"steps": [step(create, "skipped"), step(delete, "cancelled", False)]},
            {"steps": [step(create, None), step("Unrelated", "success")]},
            {},
        ]
        with (
            patch.object(
                history, "runs", side_effect=[[{"id": 1, "run_attempt": 3}], []]
            ),
            patch.object(
                history, "api", return_value={"jobs": jobs, "total_count": len(jobs)}
            ) as api,
        ):
            counts = history.first_attempt_counts(START, END)
        api.assert_called_once_with("runs/1/attempts/1/jobs")
        self.assertEqual(counts["Creation"], {"success": 2, "failure": 1})
        self.assertEqual(counts["Deletion"], {"failure": 1, "cancelled": 1})
        output = io.StringIO()
        with redirect_stdout(output):
            history.report(START, END, counts)
        self.assertIn("| Creation | 2 | 3 | 66.67% | Below target |", output.getvalue())
        self.assertIn("| Deletion | 0 | 2 | 0.00% | Below target |", output.getvalue())

    def test_no_attempts_and_exact_threshold(self):
        counts = {"Creation": Counter(), "Deletion": Counter(success=99, failure=1)}
        output = io.StringIO()
        with redirect_stdout(output):
            history.report(START, END, counts)
        self.assertIn("| Creation | 0 | 0 | — | No attempts |", output.getvalue())
        self.assertIn("| Deletion | 99 | 100 | 99.00% | Met |", output.getvalue())

    def test_run_search_splits_capped_ranges_and_paginates(self):
        first_half = "2026-11-01T00:00:00Z..2026-11-15T23:59:59Z"
        second_half = "2026-11-16T00:00:00Z..2026-11-30T23:59:59Z"
        calls = []

        def api(path, *, created, page=1):
            calls.append((created, page))
            if created == first_half and page == 1:
                return {"total_count": 101, "workflow_runs": list(range(100))}
            if created == first_half and page == 2:
                return {"total_count": 101, "workflow_runs": [100]}
            if created == second_half:
                return {"total_count": 1, "workflow_runs": [101]}
            return {"total_count": 1000, "workflow_runs": []}

        with patch.object(history, "api", side_effect=api):
            self.assertEqual(list(history.runs("ci.yml", START, END)), list(range(102)))
        self.assertEqual(
            calls[1:], [(first_half, 1), (first_half, 2), (second_half, 1)]
        )
