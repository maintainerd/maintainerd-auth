# UIX-338: The first click on Save does nothing when the last field is wrong

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `web/platform/src/lib/submitClicks.ts` |

## Summary
Pressing the button takes the focus out of the field, its error appears, and the button moves down before the click is complete.

## Acceptance criteria
- [x] A press on a submit button leaves the focus where it is, and the click saves or shows every error.
- [x] The browser's own pop-up ("Please include an '@'") no longer replaces the message on the field.
