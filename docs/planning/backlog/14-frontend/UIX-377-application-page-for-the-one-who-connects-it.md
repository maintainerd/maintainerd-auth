# UIX-377: The page of an application starts with what its developer needs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Improvement |
| Severity | Medium |
| Confidence | Confirmed (design approved by the owner, 2026-12-29) |
| Mode | Both |
| Component | web/console |

## Problem

The page of an application was a list of tabs with settings. The values a developer copies (issuer, client id, redirect address) were in three of them.

## Change

"Paste into your app" shows them as one block to copy. The tabs follow what one does with an application: connect it, choose how people sign in, choose what it may do.

## Tests

`web/console/src/pages/clients/details/ClientDetailsPage.test.tsx`, `web/e2e/tests/console/clients`.
