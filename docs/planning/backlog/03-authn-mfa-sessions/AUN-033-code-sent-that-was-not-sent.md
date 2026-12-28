# AUN-033: "Code sent" is shown when the message could not be sent

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test with an SMS provider that refuses, 2026-12-27) |
| Mode | Both |
| Component | `internal/mfa`, `internal/user`, the phone forms of the login app |

## Summary
Adding a phone, verifying a phone, adding an email code and confirming a sensitive action all answered "sent" when the provider refused the message or none was set up. The person waited for a code that never came. The phone forms also accepted a number without a country code, which no provider can deliver to.

## Acceptance criteria
- [x] A signed-in user is told that the code could not be sent (503).
- [x] Sign-in by SMS still answers the same for every number, so it does not reveal who has an account.
- [x] The two phone forms ask for a number that starts with + and the country code.
