# UIX-343: Sections of a console page are not headings

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Accessibility |
| Severity | Low |
| Confidence | Confirmed (axe and heading outline of 74 pages, 2026-12-27) |
| Mode | Both |
| Component | `CardTitle`, `DetailHeaderCard` |

## Summary
Card titles were plain text, so a screen reader could not list or jump between the sections of a page, and the headings inside a card skipped a level. Card titles are now level 2 headings, and the messaging pages have one page title instead of two.

## Acceptance criteria
- [x] Every page has one level 1 heading and no skipped level.
