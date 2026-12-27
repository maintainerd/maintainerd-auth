# UIX-331: An error message covers the form's submit button

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (CI run 52063763210, test C-USR-03b, 2026-12-27) |
| Mode | Both |
| Component | `web/console/src/App.tsx` (toast container), form footers |

## Summary
Error messages appear at the bottom right, where a form's submit button can be. While the pointer rests there the message does not close by itself, so a corrected form cannot be sent until the person closes the message. C-USR-03b failed on this in two runs on 2026-12-27.

## Acceptance criteria
- [x] Correcting a form closes the error messages on screen, so the submit button is free. Field errors stay on their fields.
- [x] C-USR-03b clicks the button right after the correction, without closing the message itself.

## Resolution
`useDismissErrorsOnEdit` (`web/platform`), mounted next to the toast container of both apps. The first input in any form dismisses the error messages; success messages and search fields outside a form are left alone. Trying again without an edit can still need one click to close the message.

Tests: `web/platform/src/hooks/useDismissErrorsOnEdit.test.tsx`, C-USR-03b.
