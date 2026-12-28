# UIX-371: An outage was reported as a deleted record on every edit form

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | web/console |

## Problem

- 14 edit forms said "… not found. It may have been removed" for every failure: a server that was down, a cut line, a refused permission. Record pages already told these apart (UIX-004); the forms did not.
- The event route form showed an empty, working form for a route that does not exist.
- Record pages and forms reported one failure twice: on the page and in a pop-up.
- Back pressed in the first instant after a save could leave the person on the list. The form that was left was still on screen, held the navigation for text that was saved, and closed before it could ask.
- In the light theme the small line under the product name had too little contrast.

## Fix

- One `RecordUnavailable` card for record pages and edit forms: "not found" only for a 404, own words for a refusal, and an outage offers "Try again".
- The reads behind those pages are quiet; the page speaks.
- A form holds only navigation that starts on its own page.
- The line under the product name has full contrast.

## Tests

`RecordUnavailable.test.tsx`, `useLeaveBlocker.test.tsx`, C-POL-14; by hand `gone.mjs` (32 pages × 4 kinds of failure) and `polb.mjs`.
