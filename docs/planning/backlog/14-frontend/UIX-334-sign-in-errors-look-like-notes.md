# UIX-334: Error messages are grey and worded for developers

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | High |
| Confidence | Confirmed (hands-on test of v0.2.0 on an empty database, 2026-12-27) |
| Mode | Both |
| Component | `web/platform/src/styles/controls.css`, `ApiError`, `LoginForm` |

## Summary
With the default theme every error box of the login app was grey on white, like a note: the theme rule of the UI package gives all alerts the theme's plain colours. A wrong password said "invalid credentials", and most server messages started in lower case.

## Acceptance criteria
- [x] Errors are red and warnings amber under every theme.
- [x] A wrong password says "The email, username or password is incorrect."
- [x] Server messages start like a sentence.
