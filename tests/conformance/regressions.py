"""Compare two conformance runs and report the modules that regressed (TST-016 case 9).

A regression is a module that passed in the previous run (no problem, and not
an expected failure) and now has a problem, or is missing from a plan that
still ran. Prints a Markdown report on stdout, or nothing when there is none;
the nightly job files it as a GitHub issue.

Usage: regressions.py <previous summary.json> <current summary.json> [<current run URL>] [<previous run URL>]
"""

import json
import os
import sys


def passed(r):
    return not r.get("problems") and not r.get("expected_failure")


def regressions(previous, current):
    """(plan, module, what now) for every module that passed before and does not now."""
    now = {(r["plan"], r["module"]): r for r in current}
    plans_now = {r["plan"] for r in current}
    out = []
    for r in previous:
        if not passed(r) or r["module"] == "(plan)":
            continue
        key = (r["plan"], r["module"])
        cur = now.get(key)
        if cur is None:
            if current and r["plan"] not in plans_now:
                continue  # the plan was dropped from plans.json on purpose
            out.append((*key, "did not run", []))
        elif not passed(cur):
            out.append((*key, cur["result"], cur.get("problems", []) + [
                f"{e['src']}: {e['msg']}" for e in cur.get("failures", [])]))
    return out


def report(found, current_url="", previous_url=""):
    lines = [f"{len(found)} OpenID conformance module(s) passed in the previous nightly run and do not now."]
    if current_url:
        lines.append(f"\nThis run: {current_url} (artifact `conformance-results`).")
    if previous_url:
        lines.append(f"Previous run: {previous_url}.")
    lines += ["", "| Plan | Module | Now |", "|---|---|---|"]
    lines += [f"| `{plan}` | `{module}` | {now} |" for plan, module, now, _ in found]
    details = [(p, m, d) for p, m, _, d in found if d]
    if details:
        lines.append("\n<details><summary>Failures</summary>\n")
        for plan, module, d in details:
            lines.append(f"**{plan} / {module}**\n")
            lines += [f"- {x[:300]}" for x in d[:10]]
            lines.append("")
        lines.append("</details>")
    lines.append("\nTriage with docs/operations/conformance.md (\"When a module fails\"). "
                 "Close this issue once the nightly run is green again.")
    return "\n".join(lines) + "\n"


def load(path):
    if not os.path.exists(path):
        return None
    with open(path) as f:
        return json.load(f)


def main(argv):
    if len(argv) < 2:
        raise SystemExit(__doc__)
    previous, current = load(argv[0]), load(argv[1])
    if not previous:
        return 0  # nothing to compare against
    found = regressions(previous, current or [])
    if found:
        sys.stdout.write(report(found, *(argv[2:4])))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
