# PLT-010: `security.CheckRateLimit` only reads a counter that most callers never write, so per-identifier throttles on forgot-password, magic-link, email verification, registration and reset are inert

> 🔁 **Duplicate of [AUN-002](../03-authn-mfa-sessions/AUN-002-credential-rate-limiters-never-fire.md)** (lead review 2026-10-15). Fix and track on AUN-002; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [AUN-002](../03-authn-mfa-sessions/AUN-002-credential-rate-limiters-never-fire.md) |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/security/security.go` (`CheckRateLimit`, `RecordFailedAttempt`), callers in `internal/authn/*` |
| Standard | OWASP ASVS V2.2.1 / V11.1.4 (anti-automation), CWE-307, CWE-799 |

## Summary
`CheckRateLimit(id)` returns an error only when `rl:count:<id>` ≥ the threshold or `rl:lock:<id>` exists. Only `RecordFailedAttempt` increments that counter, and it is called from `internal/mfa` and `internal/user` only. None of the authn call sites below records anything, so each throttle always passes. The comment justifying the fail-open IP limiter (`internal/platform/middleware/rate_limit.go:206-210`) says the brute-forceable credential paths are covered by `security.CheckRateLimit*`, which fails closed. For the paths below that layer does not exist.

## Evidence
API contract, `internal/platform/security/security.go:409-463` (read-only) versus `:466-491` (writer).
`grep -rn "RecordFailed" internal --include=*.go | grep -v _test` lists only `internal/mfa/service_mfa.go` and `internal/user/{handler,service}_account.go`.

Inert call sites:
| File:line | Identifier | Extra outer limit |
|---|---|---|
| `internal/authn/handler_forgot_password.go:82` | `req.Email` | 10/min/IP/path |
| `internal/authn/handler_email_verification.go:91` (send), `:190` (verify) | `req.Email` | **none** beyond 100/min/IP/path (`router.go:263`) |
| `internal/authn/handler_magic_link.go:95` (send), `:177` (verify) | `req.Email`, client IP | **none** beyond 100/min/IP/path (`router.go:264-269`) |
| `internal/authn/service_register.go:408` | `username` | 10/min/IP/path |
| `internal/authn/handler_reset_password.go:128` | reset token | 10/min/IP/path |
| `internal/authn/service_login.go:231-234` | `tenant:username` | DB lockout (`checkLockout`/`recordLockoutFailure`, `:262,:327`) is the real control, so the Redis check is dead code |
| `internal/authn/service_sms_login.go:102,194` | phone | see PLT-003 |

`internal/mfa/service_mfa.go:63-70` documents the same bug class ("dead code guarding a metered, billable side effect") and fixed it for MFA only.

## Impact / failure scenario
- Email bombing and cost: `POST /magic-link/send` and `/email-verification/send` for a victim address from many IPs (or one IPv6 /64, see PLT-011) send unlimited emails, hurting sender reputation and causing provider throttling or suspension.
- The forgot-password per-email throttle is advertised but absent.
- Per-username registration abuse limits are absent.
- Engineers reading the code reasonably believe these paths are protected.

## Root cause
A split check/record API in which the record half is optional and easy to forget.

## Recommended fix
- Replace the pair with an atomic `security.Hit(ctx, key, limit, window) (allowed bool, err error)` (INCR + PEXPIRE, as `rateLimitHitScript` already does), and keep fail-closed semantics for credential paths.
- For send endpoints, count every request (success or not) per recipient and per IP. For verify endpoints, record each failure.
- Delete the dead Redis check in login, or wire it to the DB lockout so there is a single source of truth.
- Mount `authRateLimit` on the email-verification and magic-link groups.

## Acceptance criteria
- [ ] The (N+1)th magic-link send for one email within the window returns 429 without pre-seeded Redis keys.
- [ ] The same holds for email-verification send, forgot-password and register-by-username.
- [ ] No production call site of a check-only limiter remains (enforced by a lint/grep test).

## Tests to add
- miniredis-backed handler tests that drive the limit through real requests for each endpoint above.
- A repo test asserting every `CheckRateLimit` key prefix has a matching record call, or remove `CheckRateLimit` from the exported API.

## Related
- PLT-003 (SMS variant), PLT-011 (outer per-IP limiter), 03-authn-mfa-sessions (flow owners).
