# AUN-002: Every pre-auth rate-limit check in internal/authn reads a counter that nothing increments, so none of them can ever trigger

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/handler_forgot_password.go`, `handler_email_verification.go`, `handler_magic_link.go`, `handler_reset_password.go`, `service_register.go`, `service_sms_login.go`, `service_login.go`, `internal/platform/security/security.go` |
| Standard | OWASP ASVS v4 V2.2.1 (anti-automation on credential endpoints); NIST SP 800-63B §5.2.2 (rate limiting / throttling) |

## Summary
`security.CheckRateLimit` only *reads* the Redis key `rl:count:<id>` (and the lock key derived from it); `security.RecordFailedAttempt` is the only thing that writes it. No file in `internal/authn` ever calls `RecordFailedAttempt`. Every `CheckRateLimit` / `CheckRateLimitWithConfig` call on the login, registration, magic-link, SMS-OTP, forgot-password, reset-password and email-verification paths therefore returns `nil` unconditionally. The codebase already diagnosed this exact defect for the MFA OTP send throttles and fixed it there, but the authn package was never corrected.

## Evidence

The read side, which promotes to a lock only once the counter crosses the threshold:

`internal/platform/security/security.go:436`
```go
	countStr, err := rateLimiterClient.Get(ctx, rateLimitCountKey(identifier)).Result()
	...
	if err != nil {
		return nil // key absent ⇒ no attempts yet
	}
	count, _ := strconv.Atoi(countStr)
	if count >= MaxLoginAttempts {
```

The write side exists but has no caller in `internal/authn`:

```
$ grep -rn "RecordFailedAttempt" internal/authn
(no matches)
```

The only `rl:count:` writers in the whole repo are `internal/mfa/service_mfa.go` (TOTP/backup/SMS/email verify + `checkAndRecordOTPSend`) and `internal/user/{handler,service}_account.go`. Every other guard reads a key nobody writes:

| Call site | Key | Writer |
|---|---|---|
| `internal/authn/service_login.go:234` | `"<tenantID>:<usernameOrEmail>"` | none |
| `internal/authn/service_register.go:408` | `username` | none |
| `internal/authn/handler_forgot_password.go:82` | `req.Email` | none |
| `internal/authn/handler_email_verification.go:91,190` | `req.Email` | none |
| `internal/authn/handler_magic_link.go:95,177` | `req.Email`, client IP | none |
| `internal/authn/handler_reset_password.go:128` | the reset token | none |
| `internal/authn/service_sms_login.go:102,194` | `sms-otp:send:<phone>`, `sms-otp:verify:<phone>` | none |

The project already documented this failure mode for the sibling package:

`internal/mfa/service_mfa.go:63`
```go
// security.CheckRateLimit only READS a counter that security.RecordFailedAttempt
// writes, so a send throttle is only real if the send itself is recorded. The
// two step-up throttles here used to check bare "mfa-sms-step-up:"/
// "mfa-email-otp-step-up:" keys that nothing ever incremented, so they returned
// nil unconditionally — dead code guarding a metered, billable side effect.
```

Login is partially covered by a second, independent mechanism — the DB-backed lockout (`checkLockout`/`recordLockoutFailure`, `service_login.go:1442`/`1463`, repository at `internal/authn/repository_user_lockout.go:61`), which *is* wired (`internal/app/services.go:429`) and does work. Nothing else on the list has a fallback. Note also `service_reset_password.go:277` calls `security.ResetFailedAttempts(user.Email)` with a key shape (`<email>`) that matches neither the login key (`<tenantID>:<identifier>`) nor anything written anywhere — another no-op.

## Impact / failure scenario
- **SMS login OTP brute force.** `POST /sms-login/verify` has no working throttle. Each OTP row caps out at 3 wrong guesses (`smsOTPMaxFailedAttempts`, `service_sms_login.go:27`, enforced by `UserOTPRepository.RecordFailure`), but `POST /sms-login/send` is equally unthrottled, so an attacker simply requests a fresh 6-digit code and spends 3 guesses on it, repeatedly. Neither endpoint is inside the strict 10 req/min per-IP group (see AUN-003), so the only ceiling is the global 100 req/min per IP.
- **Email-verification OTP brute force.** 6 digits, 1-hour TTL (`service_email_verification.go:25,28`), and `user_tokens` carries no `failed_attempts` column at all, so there is no per-token cap either.
- **Mail/SMS flooding.** Forgot-password and magic-link sends are unbounded per address, so a single address can be mail-bombed and a single phone number SMS-bombed (see also AUN-004).
- **Registration flooding** beyond whatever `enforceRegistrationAbuseControls` covers.
- Operationally: the "account locked after N failed attempts" security event from `security.go:450` can never be emitted, so the Redis-tier lockout telemetry is permanently silent.

## Root cause
A check/record pair where only the check was wired at each call site, plus a second abstraction (the DB lockout store) that was added for login and never extended to the other credential endpoints — leaving the Redis tier as plausible-looking dead code.

## Recommended fix
- At each call site, pair the check with a record on failure (and a reset on success), exactly as `internal/mfa/checkAndRecordOTPSend` and `internal/user/handler_account.go` already do. For *send*-style endpoints (magic link, forgot password, email verification, SMS send) record on every call, not only on failure — the metered side effect is the send itself.
- Add `security.RecordFailedAttempt(rateLimitIdentifier)` to `loginService.recordFailedLogin` (`service_login.go:961`) so the Redis tier agrees with the DB lockout, or delete the Redis tier from the login path entirely and rely solely on `lockoutRepo` — but do not leave both with one of them inert.
- Fix `service_reset_password.go:277` to clear the same key shape the lockout path uses, or drop the call.
- Add a lint/CI check (or a package-level test) asserting that every `CheckRateLimit` key prefix used in the repo has at least one `RecordFailedAttempt` writer.

## Acceptance criteria
- [ ] Each endpoint in the table above increments its counter and the N+1th attempt within the window is rejected with 429.
- [ ] Successful authentication/verification resets the counter for that identifier.
- [ ] `recordFailedLogin` writes the same identifier `CheckRateLimitWithConfig` reads (or the Redis tier is removed from login).
- [ ] A test asserts no `CheckRateLimit` key family is left without a writer.

## Tests to add
- `internal/authn/service_sms_login_test.go`: N+1 verify attempts for the same phone → 429, and the limiter is consulted before the OTP lookup.
- `internal/authn/service_forgot_password_test.go` / `handler_magic_link_test.go`: N+1 sends for the same address → 429 and no further mail dispatch.
- `internal/authn/service_email_verification_test.go`: N+1 verify attempts for the same address → 429.
- `internal/authn/service_login_test.go`: a failed login increments the Redis counter (fake limiter) as well as the DB lockout row.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [PLT-010](../07-platform-infra/PLT-010-read-only-checkratelimit-leaves-identifier-throttles-inert.md)
- AUN-003 (credential routes outside the strict per-IP group) — the two together are what make the SMS/email OTP brute force practical.
- AUN-004 (SMS daily budget disabled) — same endpoint, compounding cost exposure.
- Area 05 (platform infra) owns `internal/platform/security/security.go` and the Redis limiter's fail-open/fail-closed policy; this ticket is about the authn call sites, not the limiter itself.

## Fix 2026-11-28
Commit b0760f2e. Every authn `CheckRateLimit` now has a writer:
- Send endpoints (forgot password, magic-link send, email-verification send) book every request with `RecordFailedAttempt` after the check, under a per-flow key `"<flow>:" + lower(trim(email))` (`emailThrottleKey`), so the 6th send for one address in 15 min returns 429 and does not reach the service. The per-flow prefix stops one flow from locking out another. Lower-casing stops casing variants from getting separate budgets.
- Email-verification verify records a failure on each wrong code and resets on success. Magic-link verify records failures per client IP. Reset password records failures per token. Register records failures per username, resets on success, and a lockout now returns 429 (via `loginRateLimitError`) instead of a 500.
- `recordFailedLogin` writes `security.RecordFailedAttempt(rateLimitIdentifier)`, the key `CheckRateLimitWithConfig` reads, so the Redis tier agrees with the DB lockout. SMS login (send/verify) and the reset-password `ResetFailedAttemptsWithConfig` key shape were already fixed at HEAD.
- Preserved: tenant lockout policy, the DB lockout tier, and the existing 429 messages and security events.
- Tests: `TestSendEndpoints_ThrottlePerAddress` (3 subtests), `TestVerifyEmail_ThrottlesWrongCodesAndResetsOnSuccess`, `TestRecordFailedLogin_WritesTheRedisCounter`. All fail when the record/reset calls are removed. The existing locked-limiter tests now use the prefixed keys.
- Not done: the "every key family has a writer" lint test.
