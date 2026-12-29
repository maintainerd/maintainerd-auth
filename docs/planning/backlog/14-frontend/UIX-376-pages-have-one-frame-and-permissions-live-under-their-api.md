# UIX-376: Every page has one frame, and permissions live under their API

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

Lists, forms and settings each had their own header and spacing. The Permissions page was a second place for what the page of an API already does: a permission always belongs to an API.

## Change

- Lists, forms and settings pages share `PageHead`, `FormPage` and the same toolbar.
- The Permissions page is gone from the menu. Its address opens the APIs, so old links keep working.
- The page of an API has everything the listing had: search, filters by status and type, add, edit and delete.

## Tests

`web/e2e/tests/console/permissions/access.spec.ts` (C-PRM-30 to C-PRM-42), `web/e2e/tests/console/apis/permissions.spec.ts`.
