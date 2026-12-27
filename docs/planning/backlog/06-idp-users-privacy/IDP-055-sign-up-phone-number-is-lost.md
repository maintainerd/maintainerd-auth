# IDP-055: The phone number that a sign-up requires is thrown away when the email is verified

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/authn/service_email_verification.go`, `internal/platform/valid`, identity app, migration 086 |

## Summary
A flow, or the tenant, may require a phone number. Verifying the email dropped every unproven number (AUN-016: it may have been typed by a stranger who signed up with this address), so the number that was just asked for was gone. Where a verified phone is required as well, the person could then not sign in at all.

Sign-up and the account pages also stored a number as it was typed. "+63 917 555 0142" and "+639175550142" counted as two numbers, and signing in by text message found only the exact spelling. The administration already stored one form.

## Acceptance criteria
- [x] The person who verifies the address and repeats the number given at sign-up keeps it. The app does that by itself in the browser of the sign-up. In every other case it is dropped, as before.
- [x] Every request that takes a number stores and compares it without separators. Migration 086 rewrites the existing ones; possible duplicates stay for an administrator.
- [x] A sign-up link with a name that no flow can have reads "no longer valid", not "could not confirm".
