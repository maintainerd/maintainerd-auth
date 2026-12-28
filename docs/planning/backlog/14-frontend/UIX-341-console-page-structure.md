# UIX-341: Tabs without names, dead help links and a page structure screen readers trip over

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Accessibility |
| Severity | Medium |
| Confidence | Confirmed (axe with every rule and hands-on test of 74 console pages, 2026-12-27) |
| Mode | Both |
| Component | `PrivateLayout`, `PageTitle`, `AppTopNav`, `DataTable`, security views, tenant members |

## Summary
Every console tab was called "Maintainerd", so several open pages, the history and a screen reader could not tell them apart. The three links under "Help & resources" led nowhere (`#`). The page had two main regions, the menu was in no region, the security pages had two top headings, and the actions column had no name. A tenant member's name was blank.

## Acceptance criteria
- [x] The tab is named after the page, "Users – Acme", and a screen reader hears the new page.
- [x] The help links open the documentation, the API reference and the issue tracker.
- [x] One main region, a named navigation region, one top heading per page, a name for the actions column.
- [x] A tenant member shows the profile's name, or the username without one.
- [x] Text cut short in a table shows in full on hover, and the menu keeps the current entry in sight.
