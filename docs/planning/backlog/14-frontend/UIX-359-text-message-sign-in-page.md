# UIX-359: The page that signs in by text message says "Validation failed" and holds on to a wrong number

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | identity app: `pages/sms-login` |

## Summary
A number that is none was answered with "Validation failed". After sending, a mistyped number could not be corrected: the only way was back to the sign-in page. In development, `MAINTAINERD_DEV_LOG_OTP` no longer showed the code, because the log hides everything called `body`.

## Acceptance criteria
- [x] The field says what a number looks like, before anything is sent.
- [x] "Use a different number" goes back one step.
- [x] The development log shows the text again, only with the flag and only in development.
