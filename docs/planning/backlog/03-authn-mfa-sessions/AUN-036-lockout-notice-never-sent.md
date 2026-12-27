# AUN-036: "Notify User On Lockout" never sends anything, and the wait is always the full one

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | `internal/authn/service_login_lockout.go` |

## Summary
The switch promises a notification when an account is locked. It only decided whether the lockout went into the event log: nobody got an email, and with the switch off the security log lost the event.

The answer to a locked sign-in named the configured length of the lock each time, also in its last minute, for a longer progressive lock, and for one that only an administrator lifts.

## Acceptance criteria
- [x] The holder of a known account with a verified address gets the security notice once per lock. It is sent beside the answer, so the response time does not tell known accounts from unknown ones.
- [x] The event is logged whatever the switch says.
- [x] `Retry-After` is what is left; a lock without an end has none.
