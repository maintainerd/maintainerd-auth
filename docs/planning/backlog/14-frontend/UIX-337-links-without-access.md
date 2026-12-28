# UIX-337: The dashboard links to pages the role cannot open

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `DashboardPage`, `PermissionsPage`, `DataTableEmpty` |

## Summary
A user without console rights saw shortcuts and "Create OAuth Client" that led to "You don't have access". Found beside it: the permissions page had no heading, and the text of empty lists was cut off.

## Acceptance criteria
- [x] The dashboard shows only links the role can open.
- [x] The permissions page has a heading and is marked in the menu.
- [x] The text of an empty list wraps.
