#!/usr/bin/env python3
"""Rebuild every ticket index table from the tickets themselves.

Each ticket's header table is the single source of truth (Status, Severity,
Type/Tier, Confidence). Edit a ticket's Status row, then run:

    python3 tickets/_tools/build_index.py

It will:
  1. add a `| Status | ⬜ Todo |` row to any ticket header that lacks one,
  2. rewrite the index table inside each area README.md,
  3. rewrite the summary + full index inside tickets/README.md.

Only the regions between `<!-- index:start -->` and `<!-- index:end -->` are
generated; everything else in the READMEs is hand-written and left alone.
"""

from __future__ import annotations

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TICKET_RE = re.compile(r"^([A-Z]{3})-(\d{3})-.*\.md$")
START, END = "<!-- index:start -->", "<!-- index:end -->"
SEVERITIES = ["Critical", "High", "Medium", "Low"]
SEV_ICON = {"Critical": "🔴 Critical", "High": "🟠 High", "Medium": "🟡 Medium", "Low": "⚪ Low"}


def norm_status(raw: str) -> str:
    # Classify by the leading marker only: the notes after it ("Partial (rows 1-9 done…)",
    # "duplicated literals") must not flip a ticket to Done or Duplicate.
    head = re.split(r"[(—]", raw.strip(), maxsplit=1)[0]
    s = head.lower()
    if "duplicate" in s or "🔁" in head:
        return "🔁 Duplicate"
    if "done" in s or "✅" in head:
        return "✅ Done"
    if "partial" in s or "progress" in s or "🟨" in head:
        return "🟨 Partial"
    if "won" in s or "🚫" in head:
        return "🚫 Won't fix"
    return "⬜ Todo"


def norm_severity(raw: str) -> str:
    for sev in SEVERITIES:
        if sev.lower() in raw.lower():
            return sev
    return "Low"


def norm_confidence(raw: str) -> str:
    if raw.lower().startswith("confirmed"):
        return "Confirmed"
    if raw.lower().startswith("likely"):
        return "Likely"
    return raw.split("(")[0].strip() or "—"


def parse_ticket(path: Path) -> dict:
    text = path.read_text(encoding="utf-8")
    lines = text.splitlines()
    title = lines[0].lstrip("# ").strip() if lines else path.stem
    # A renumbered ticket must carry its new id in the heading too, or two ids name one ticket.
    file_id = re.match(r"[A-Z]+-\d+", path.name)
    head_id = re.match(r"[A-Z]+-\d+", title)
    if file_id and head_id and file_id.group(0) != head_id.group(0):
        raise SystemExit(f"{path}: heading says {head_id.group(0)}, file name says {file_id.group(0)}")
    if ":" in title:
        title = title.split(":", 1)[1].strip()
    fields: dict[str, str] = {}
    in_table = False
    for line in lines[1:40]:
        if line.startswith("| Field"):
            in_table = True
            continue
        if in_table:
            if not line.startswith("|"):
                break
            cells = [c.strip() for c in line.strip().strip("|").split("|")]
            if len(cells) >= 2 and not set(cells[0]) <= {"-", ":"}:
                fields[cells[0]] = cells[1]
    m = TICKET_RE.match(path.name)
    dup = re.search(r"Duplicate of \[?([A-Z]{3}-\d{3})", fields.get("Status", ""))
    if dup:
        title = f"{title} (→ {dup.group(1)})"
    return {
        "id": f"{m.group(1)}-{m.group(2)}",
        "path": path,
        "title": title.replace("|", "\\|"),
        "status": norm_status(fields.get("Status", "")),
        "severity": norm_severity(fields.get("Severity", "")),
        "type": (fields.get("Type") or fields.get("Tier") or "—").split("·")[0].strip(),
        "confidence": norm_confidence(fields.get("Confidence", "—")),
        "has_status": "Status" in fields,
    }


def ensure_status_row(path: Path) -> None:
    lines = path.read_text(encoding="utf-8").splitlines(keepends=True)
    for i, line in enumerate(lines[:40]):
        if line.startswith("| Field") and i + 1 < len(lines) and lines[i + 1].startswith("|---"):
            lines.insert(i + 2, "| Status | ⬜ Todo |\n")
            path.write_text("".join(lines), encoding="utf-8")
            return


def sort_key(t: dict) -> tuple:
    return (SEVERITIES.index(t["severity"]), t["id"])


def table(tickets: list[dict], base: Path, with_area: bool = False) -> str:
    head = "| Status | ID | Severity | Type | Title | Confidence |"
    sep = "|---|---|---|---|---|---|"
    if with_area:
        head = "| Status | ID | Area | Severity | Type | Title | Confidence |"
        sep = "|---|---|---|---|---|---|---|"
    rows = [head, sep]
    for t in sorted(tickets, key=sort_key):
        link = f"[{t['id']}]({t['path'].relative_to(base).as_posix()})"
        area = f" {t['path'].parent.name} |" if with_area else ""
        rows.append(
            f"| {t['status']} | {link} |{area} {SEV_ICON[t['severity']]} | {t['type']} | {t['title']} | {t['confidence']} |"
        )
    return "\n".join(rows)


def replace_region(path: Path, generated: str) -> None:
    body = path.read_text(encoding="utf-8") if path.exists() else ""
    block = f"{START}\n{generated}\n{END}"
    if START in body and END in body:
        before, rest = body.split(START, 1)
        _, after = rest.split(END, 1)
        body = before + block + after
    else:
        # First run: swap the first ticket table the area agent wrote (header row
        # mentions ID) for the generated block, or append when there is none.
        lines = body.splitlines()
        start = next((i for i, l in enumerate(lines) if l.startswith("|") and " ID " in l), None)
        if start is None:
            body = body.rstrip() + "\n\n" + block + "\n"
        else:
            end = start
            while end < len(lines) and lines[end].startswith("|"):
                end += 1
            body = "\n".join(lines[:start] + [block] + lines[end:]) + "\n"
    path.write_text(body, encoding="utf-8")


def main() -> None:
    areas = sorted(p for p in ROOT.iterdir() if p.is_dir() and p.name[:2].isdigit())
    all_tickets: list[dict] = []
    summary = [
        "| Area | 🔴 Critical | 🟠 High | 🟡 Medium | ⚪ Low | Open total | ✅ Done | 🔁 Merged dupes |",
        "|---|---|---|---|---|---|---|---|",
    ]
    for area in areas:
        files = sorted(p for p in area.iterdir() if TICKET_RE.match(p.name))
        for f in files:
            if not parse_ticket(f)["has_status"]:
                ensure_status_row(f)
        tickets = [parse_ticket(f) for f in files]
        all_tickets.extend(tickets)
        if tickets:
            replace_region(area / "README.md", table(tickets, area))
        live = [t for t in tickets if t["status"] != "🔁 Duplicate"]
        counts = [sum(t["severity"] == s for t in live) for s in SEVERITIES]
        done = sum(t["status"] == "✅ Done" for t in live)
        summary.append(
            f"| [{area.name}]({area.name}/README.md) | "
            + " | ".join(map(str, counts))
            + f" | {len(live)} | {done}/{len(live)} | {len(tickets) - len(live)} |"
        )
    live = [t for t in all_tickets if t["status"] != "🔁 Duplicate"]
    totals = [sum(t["severity"] == s for t in live) for s in SEVERITIES]
    done = sum(t["status"] == "✅ Done" for t in live)
    summary.append(
        "| **Total** | " + " | ".join(f"**{n}**" for n in totals)
        + f" | **{len(live)}** | **{done}/{len(live)}** | **{len(all_tickets) - len(live)}** |"
    )
    generated = (
        "### Summary by area\n\n" + "\n".join(summary)
        + "\n\n### All tickets (most severe first)\n\n" + table(all_tickets, ROOT, with_area=True)
    )
    replace_region(ROOT / "README.md", generated)
    print(f"indexed {len(all_tickets)} tickets across {len(areas)} areas")


if __name__ == "__main__":
    main()
