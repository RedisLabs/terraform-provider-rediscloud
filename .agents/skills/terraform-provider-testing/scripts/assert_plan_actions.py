#!/usr/bin/env python3
"""Check planned resource actions without exposing plan values."""

import argparse
import json
import sys


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--expect", action="append", nargs=2, default=[], metavar=("ADDRESS", "ACTIONS"),
        help="Exact resource address and ordered actions, e.g. delete,create. Repeat per address.",
    )
    args = parser.parse_args()
    expected = {address: actions.split(",") for address, actions in args.expect}
    if len(expected) != len(args.expect):
        parser.error("duplicate expected address")

    plan = json.load(sys.stdin)
    if not isinstance(plan, dict) or not str(plan.get("format_version", "")).startswith("1.") or "planned_values" not in plan:
        raise ValueError("expected Terraform JSON plan format 1.x")
    if plan.get("errored") or plan.get("complete") is False or plan.get("deferred_changes"):
        raise ValueError("plan errored, is incomplete, or contains deferred changes")
    actual = {}
    for item in plan.get("resource_changes", []):
        address = item["address"]
        actions = item["change"]["actions"]
        if address in actual:
            raise ValueError(f"multiple changes at {address}; inspect deposed instances separately")
        actual[address] = actions
        if (item.get("previous_address") and item["previous_address"] != address) or item["change"].get("importing"):
            raise ValueError(f"move or import at {address}; verify its identity separately")
    failed = False
    for address in sorted(actual.keys() | expected.keys()):
        if address in expected:
            want = expected[address]
        else:
            want = ["no-op"]
        if actual.get(address) != want:
            print(f"{address}: expected {want}, observed {actual.get(address, 'absent')}", file=sys.stderr)
            failed = True
    return int(failed)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, KeyError, TypeError) as error:
        sys.exit(f"Invalid or unsupported plan: {error}")
