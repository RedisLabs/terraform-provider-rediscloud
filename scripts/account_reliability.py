import json
import subprocess
from collections import Counter
from datetime import datetime, timedelta, timezone
from urllib.parse import urlencode


WORKFLOWS = ("terraform_provider_pr.yml", "terraform_provider_main.yml")
PHASE_STEPS = {
    "Create ephemeral credentials": "Creation",
    "Delete ephemeral credentials": "Deletion",
}


def api(path, **params):
    query = urlencode({"per_page": 100, **params})
    endpoint = f"repos/{{owner}}/{{repo}}/actions/{path}?{query}"
    output = subprocess.check_output(["gh", "api", endpoint])
    return json.loads(output)


def records(path, field, first_page, **params):
    yield from first_page[field]
    for page in range(2, (first_page["total_count"] + 99) // 100 + 1):
        yield from api(path, page=page, **params)[field]


def timestamp(value):
    return value.strftime("%Y-%m-%dT%H:%M:%SZ")


def runs(workflow, start, end):
    path = f"workflows/{workflow}/runs"
    window = f"{timestamp(start)}..{timestamp(end)}"
    first = api(path, created=window)
    # GitHub caps a filtered run search at 1,000 results. Split inclusive
    # UTC-second ranges before paginating so the denominator stays complete.
    if first["total_count"] >= 1000:
        if start == end:
            raise RuntimeError(
                f"Too many runs for a complete report at {timestamp(start)}"
            )
        middle = start + timedelta(seconds=int((end - start).total_seconds()) // 2)
        yield from runs(workflow, start, middle)
        yield from runs(workflow, middle + timedelta(seconds=1), end)
    else:
        yield from records(path, "workflow_runs", first, created=window)


def first_attempt_counts(start, end):
    counts = {phase: Counter() for phase in PHASE_STEPS.values()}
    for workflow in WORKFLOWS:
        for run in runs(workflow, start, end):
            path = f"runs/{run['id']}/attempts/1/jobs"
            for job in records(path, "jobs", api(path)):
                for step in job.get("steps", []):
                    phase = PHASE_STEPS.get(step["name"])
                    result = step.get("conclusion")
                    if (
                        phase
                        and step.get("started_at")
                        and result
                        and result != "skipped"
                    ):
                        counts[phase][result] += 1
    return counts


def report(start, end, counts):
    print("## Ephemeral acceptance accounts")
    print(f"\nWorkflow runs created from {timestamp(start)} through {timestamp(end)}.")
    print("Each phase counts completed dispatch steps from workflow attempt 1.")
    print(
        "Skipped and unstarted steps are excluded. Cancelled steps count if they started."
    )
    print("\n| Phase | Successful | Attempted | First-attempt success | 99% target |")
    print("| --- | ---: | ---: | ---: | --- |")
    for phase, results in counts.items():
        successes = results["success"]
        attempts = sum(results.values())
        rate = f"{100 * successes / attempts:.2f}%" if attempts else "—"
        target = "No attempts"
        if attempts:
            target = "Met" if successes * 100 >= attempts * 99 else "Below target"
        print(f"| {phase} | {successes} | {attempts} | {rate} | {target} |")


if __name__ == "__main__":
    # The API's created range includes both endpoints at one-second precision.
    now = datetime.now(timezone.utc).replace(microsecond=0)
    start = now - timedelta(days=30)
    end = now - timedelta(seconds=1)
    report(start, end, first_attempt_counts(start, end))
