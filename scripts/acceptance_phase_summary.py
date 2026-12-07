import hashlib
import os
import re
from pathlib import Path


def run_url(repository, run_id):
    if re.fullmatch(r"[1-9][0-9]*", run_id):
        return f"{os.environ['GITHUB_SERVER_URL']}/{repository}/actions/runs/{run_id}"
    return None


def main():
    env = os.environ
    phases = {}
    first_failure = first_cancelled = None
    for row in env["PHASE_STEPS"].strip().splitlines():
        phase, step, outcome = row.strip().split("|")
        outcome = outcome or "skipped"
        if outcome not in {"success", "failure", "cancelled", "skipped"}:
            raise ValueError("Unexpected GitHub Actions step outcome")
        phases.setdefault(phase, []).append((step, outcome))
        if outcome == "failure" and first_failure is None:
            first_failure = step
        if outcome == "cancelled" and first_cancelled is None:
            first_cancelled = step

    attempt = int(env["GITHUB_RUN_ATTEMPT"])
    lines = [
        f"### Acceptance account lifecycle · attempt {attempt}",
        "",
        "| Phase | Outcome | Steps |",
        "| --- | --- | --- |",
    ]
    for phase, steps in phases.items():
        outcomes = {outcome for _, outcome in steps}
        if "failure" in outcomes:
            result = "failure"
        elif "cancelled" in outcomes:
            result = "cancelled"
        elif len(outcomes) == 1:
            result = next(iter(outcomes))
        else:
            result = "partially run"
        details = ", ".join(f"{name} ({outcome})" for name, outcome in steps)
        lines.append(f"| {phase} | {result} | {details} |")

    lines.append("")
    if first_failure:
        lines.append(f"**First failed step** · {first_failure}")
    elif first_cancelled:
        lines.append(f"**First cancelled step** · {first_cancelled}")
    else:
        lines.append("No failed or cancelled step was reported.")

    inventory = Path(env["RUNNER_TEMP"]) / "account-inventory.md"
    if env["INVENTORY_OUTCOME"] in {"success", "failure", "cancelled"} and inventory.is_file():
        lines.extend(["", inventory.read_text(encoding="utf-8").rstrip()])
    if env["INVENTORY_OUTCOME"] in {"failure", "cancelled"}:
        lines.extend(["", "Inventory did not complete. Remaining resources could not be fully verified."])

    private_repo = f"{env['PRIVATE_OWNER']}/{env['PRIVATE_REPO']}"
    for label, key in [
        ("Provisioning run", "CREATE_RUN_ID"),
        ("Cleanup run", "DELETE_RUN_ID"),
    ]:
        url = run_url(private_repo, env.get(key, ""))
        if url:
            lines.extend(["", f"[{label}]({url})"])
    if attempt > 1:
        url = run_url(env["GITHUB_REPOSITORY"], env["GITHUB_RUN_ID"])
        if url:
            lines.extend(["", f"[Original attempt]({url}/attempts/1)"])

    summary = "\n".join(lines) + "\n"
    with Path(env["GITHUB_STEP_SUMMARY"]).open("a", encoding="utf-8") as out:
        out.write(summary)
    if attempt == 1:
        (Path(env["RUNNER_TEMP"]) / "account-attempt.md").write_text(
            summary, encoding="utf-8"
        )
    digest = hashlib.sha256(env["TEST_PATTERN"].encode()).hexdigest()
    with Path(env["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as out:
        out.write(f"artifact=account-attempt-{digest}\n")


if __name__ == "__main__":
    main()
