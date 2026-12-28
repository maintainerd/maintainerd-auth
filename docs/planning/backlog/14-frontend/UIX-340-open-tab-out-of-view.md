# UIX-340: The open tab can be out of view

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-27) |
| Mode | Both |
| Component | `DetailTabs` |

## Summary
Security has nine tabs, and at 1280 pixels the last three do not fit. Opening "Signing Keys" from the search or a link showed a bar with no tab marked.

## Acceptance criteria
- [x] The open tab is scrolled into view, on load and when it changes.
