# UIX-350: A long name makes the page wider than the screen

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (records with the longest allowed names, 2026-12-28) |
| Mode | Both |
| Component | `DetailHeaderCard`, `FormPageHeader`, `ListingItemCard`, `AuthPageHeading` |

## Summary
A name, identifier or email without spaces was never broken. With the longest allowed values the detail and edit pages of clients and APIs were up to 2,000 pixels too wide, and the Edit and menu buttons were out of sight.

## Acceptance criteria
- [x] Every tab of a role, service, API, client and user with the longest names, and their edit pages, fit at 1280 and 390 pixels.
