# PLT-064: People behind one internet address lock each other out of signing in

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Availability |
| Severity | High |
| Confidence | Confirmed (hands-on test, 2026-12-27: a visitor who opened 11 login pages in a minute was refused a session renewal) |
| Mode | Both |
| Component | `internal/server/router.go`, `FailedAttemptRateLimitMiddleware` |

## Summary
Every sign-in, session renewal and second factor counted against a limit of 10 a minute for one IP address, successful or not, and everything else against 100 a minute. A company, a school or a mobile network is one address to the server. The eleventh colleague who signed in within a minute got "rate limit exceeded", and with about 150 people signed in, renewing their sessions every 15 minutes reached the same limit. Every visit without a session also spent one of the 10. OAU-008 had solved this for the token endpoint only.

## Decision
Count failures, not sign-ins, as Auth0's Suspicious IP Throttling does for logins (https://auth0.com/docs/secure/attack-protection/suspicious-ip-throttling). Routes that create an account or send a message still count every request, because each one costs money or reaches somebody's inbox. The limits per account, the lockout and the threat detection are unchanged.

## Acceptance criteria
- [x] 100 successful sign-ins from one address in a minute pass.
- [x] The 21st failed attempt of a minute is refused, also when all are sent at once.
- [x] A visit without a session does not count.
- [x] The three limits can be set: `PUBLIC_RATE_PER_MINUTE`, `AUTH_FAIL_RATE_PER_MINUTE`, `AUTH_RATE_PER_MINUTE`.
