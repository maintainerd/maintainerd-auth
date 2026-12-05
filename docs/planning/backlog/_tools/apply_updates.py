#!/usr/bin/env python3
"""Apply a fixer's ticket-update file to the ticket folders.

Format (one block per ticket):
    ## <ID> [optional area] — Status: <status text>
    ## Fix 2026-11-28
    <body lines...>
Each block sets the ticket's `| Status |` row and appends the Fix section.
Usage: python3 apply_updates.py <updates.md>
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
text = Path(sys.argv[1]).read_text(encoding="utf-8")
head = re.compile(r"^## ([A-Z]{3}-\d{3})\b.*?Status:\s*(.+)$", re.M)
marks = list(head.finditer(text))
for i, m in enumerate(marks):
    tid, status = m.group(1), m.group(2).strip()
    if status.lower().startswith("unchanged"):
        print(f"KEEP {tid}: status unchanged")
        continue
    end = marks[i + 1].start() if i + 1 < len(marks) else len(text)
    body = text[m.end():end]
    # Drop a trailing "## Not touched ..." style section that is not a ticket block.
    body = re.split(r"^## (?![A-Z]{3}-\d{3}|Fix )", body, flags=re.M)[0].strip()
    files = list(ROOT.glob(f"*/{tid}-*.md"))
    if len(files) != 1:
        print(f"SKIP {tid}: {len(files)} files")
        continue
    f = files[0]
    s = f.read_text(encoding="utf-8")
    s, n = re.subn(r"^\| Status \|.*\|$", f"| Status | {status} |", s, count=1, flags=re.M)
    if not n:
        print(f"SKIP {tid}: no Status row")
        continue
    if body and body not in s:
        s = s.rstrip("\n") + "\n\n" + body + "\n"
    f.write_text(s, encoding="utf-8")
    print(f"OK   {tid}: {status}")
