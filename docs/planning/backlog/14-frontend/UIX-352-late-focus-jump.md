# UIX-352: The jump to the first error interrupts somebody already correcting the form

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (browser test C-WHK-33 in CI, 2026-12-28) |
| Mode | Both |
| Component | `web/platform/src/lib/submitClicks.ts`, both apps |

## Summary
After a refused save, UIX-348 moved the focus to the first field with an error a tenth of a second later, whatever happened in between. Somebody who had clicked into another field by then typed into the wrong one.

## Acceptance criteria
- [x] The focus moves as soon as an error shows.
- [x] It does not move after a key, a click or an input.
