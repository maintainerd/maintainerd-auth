# UIX-348: Settings forms accept decimals the server refuses, and the focus stays far from the first error

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Usability |
| Severity | Low |
| Confidence | Confirmed (26 console forms with 7 kinds of input each, 2026-12-28) |
| Mode | Both |
| Component | Console validation schemas, `focusFirstError` |

## Summary
"1.5" minutes passed the session, token, lockout, threat and MFA forms and came back as "Invalid request body". An empty issuer showed "totp_issuer is a required field". In these forms the focus stayed on the last field typed in, so somebody who cannot see the page did not land on the first error.

## Acceptance criteria
- [x] A decimal is refused on its field: "Must be a whole number".
- [x] After a refused submit the focus is on the first field with an error, in both apps.
