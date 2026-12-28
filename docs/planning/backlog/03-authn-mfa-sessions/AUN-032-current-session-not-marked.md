# AUN-032: The session list does not say which one is this browser

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Medium |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `GET /account/sessions`, `AccountSessionsPage` |

## Summary
Two sessions of the same browser type look the same, so revoking "the other one" could sign you out here.

## Acceptance criteria
- [x] Each session has `is_current`, from the signed `sid` claim.
- [x] The page marks this browser and lists it first.
