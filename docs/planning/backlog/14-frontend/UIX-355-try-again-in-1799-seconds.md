# UIX-355: "You can try again in 1,799 seconds", and nobody else can sign in meanwhile

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | hosted sign-in, both apps |

## Summary
A lockout counted down in seconds, announced to screen readers every second. The sign-in button stayed off for the whole time, for every account, and also after an administrator had lifted the lock.

## Acceptance criteria
- [x] Waits read "45 seconds", "30 minutes" or "3 hours", in the language of the page.
- [x] The countdown is a timer, which screen readers do not announce by themselves.
- [x] A locked account leaves the form usable; a rate limit, which is on the address, still disables it.
