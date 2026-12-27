# UIX-331: An error message covers the form's submit button

| Field | Value |
|---|---|
| Status | ⬜ Not started |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (CI run 52063763210, test C-USR-03b, 2026-12-27) |
| Mode | Both |
| Component | `web/console/src/App.tsx` (toast container), form footers |

## Summary
Error messages appear at the bottom right, where a form's submit button can be. While the pointer rests there the message does not close by itself, so a corrected form cannot be sent until the person closes the message. C-USR-03b failed on this once and passed on a rerun.

## Acceptance criteria
- [ ] A message never covers the submit button of the form it belongs to.
- [ ] C-USR-03b clicks the button right after a refusal, without waiting for the message.
