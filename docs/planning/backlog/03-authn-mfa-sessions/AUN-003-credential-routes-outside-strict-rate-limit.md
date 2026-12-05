# AUN-003: Magic-link, email-verification and SMS-login endpoints are mounted outside the strict credential rate-limit group

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go`, `internal/authn/routes.go`, `internal/authn/service_email_verification.go` |
| Standard | OWASP ASVS v4 V2.2.1; NIST SP 800-63B §5.1.1.2 (throttling of OTP verifiers), §5.2.2 |

## Summary
The public router builds a 10 req/min-per-IP limiter for "credential / credential-reset endpoints" and applies it to login, register, forgot-password, reset-password and backup-code recovery. Magic-link send/verify, email-verification send/verify and SMS-login send/verify are mounted in *different* groups that get the tenant/maintenance/IP-restriction middleware but not that limiter. Combined with AUN-002 (the in-service limiter is inert), those six endpoints are governed only by the global 100 req/min per-IP ceiling, and the email-verification OTP additionally has no per-token attempt cap of any kind.

## Evidence

`internal/server/router.go:232` builds the strict limiter, and lines 246–259 apply it to exactly five route families:

```go
	authRateLimit := securityMiddleware.IPRateLimitMiddleware(application.RedisClient, 10, time.Minute)
	...
		api.Group(func(rl chi.Router) {
			rl.Use(authRateLimit)
			...
			authn.RegisterPublicRoute(rl, h.register)
			authn.LoginPublicRoute(rl, h.login)
			authn.ForgotPasswordPublicRoute(rl, h.forgotPassword)
			user.RecoveryRoute(rl, h.account)
			authn.ResetPasswordPublicRoute(rl, h.resetPassword)
		})
```

The three credential families that follow do not take it:

`internal/server/router.go:263`
```go
		authn.EmailVerificationPublicRoute(api, h.emailVerification)   // no authRateLimit
		api.Group(func(ml chi.Router) {
			ml.Use(authEndpointIPRestriction); ml.Use(authEndpointMaintenance); ml.Use(authEndpointTenantStatus)
			authn.MagicLinkPublicRoute(ml, h.magicLink)                 // no authRateLimit
		})
```
`internal/server/router.go:303`
```go
		api.Group(func(sms chi.Router) {
			sms.Use(authEndpointIPRestriction); sms.Use(authEndpointMaintenance); sms.Use(authEndpointTenantStatus)
			authn.SMSLoginPublicRoute(sms, h.smsLogin)                  // no authRateLimit
		})
```

Only the global ceiling applies to them: `router.go:208` — `r.Use(securityMiddleware.IPRateLimitMiddleware(application.RedisClient, 100, time.Minute))`.

The email-verification code is 6 digits with a 1-hour default TTL and is stored in `user_tokens`, a table with no failure counter (contrast `user_otps.failed_attempts`, used by the SMS path):

`internal/authn/service_email_verification.go:25`
```go
const EmailVerificationOTPLength = 6
const EmailVerificationOTPTTL = 1 * time.Hour
```

`VerifyEmail` looks the code up by hash and compares the submitted email, with no attempt accounting on the matched token (`service_email_verification.go:246`–`289`).

## Impact / failure scenario
- A 6-digit SMS login code (`/sms-login/send` + `/sms-login/verify`) can be ground down at 100 req/min per IP — ~33 send+verify cycles per minute per IP, 3 guesses per issued code. From a modest pool of IPs the 10^6 space is exhaustible inside the 10-minute OTP TTL window for a targeted phone number, yielding a full session (`VerifyOTP` mints access/ID/refresh tokens).
- The email-verification code has no attempt cap at all and a 1-hour window; the same arithmetic applies with an order of magnitude more time.
- Magic-link send is both an enumeration oracle (AUN-006) and a mail-bomb primitive at 100/min.

## Root cause
The limiter was applied route-family-by-route-family rather than to the whole unauthenticated credential surface, and three families that were added later (or moved for IP-restriction scoping) were mounted in sibling groups that only inherited the tenant gates.

## Recommended fix
- Apply `authRateLimit` to the magic-link, email-verification and SMS-login groups as well — ideally by composing one `credentialSurface` middleware stack (`authRateLimit` + `authEndpointIPRestriction` + `authEndpointMaintenance` + `authEndpointTenantStatus`) and using it for every unauthenticated credential family, so a new family cannot be mounted without it.
- Give the email-verification token a `failed_attempts` cap equivalent to `user_otps` (invalidate after N wrong submissions for the same address), or move email verification onto the `user_otps` store which already has it.
- Consider raising email-verification entropy (8 digits or an opaque token for the link form) now that it is also used to flip `status` to active.

## Acceptance criteria
- [ ] All six endpoints return 429 after 10 requests/min from one IP.
- [ ] A route-registration test asserts every unauthenticated credential route carries the strict limiter.
- [ ] N wrong email-verification codes for one address invalidate the outstanding token.

## Tests to add
- `internal/server/router_test.go` (or a new routes test): enumerate the public router's credential paths and assert the strict limiter middleware is present on each.
- `internal/authn/service_email_verification_test.go`: N+1 wrong codes → token invalidated and subsequent correct code rejected.

## Related
- AUN-002 (the in-service limiters are no-ops) — this ticket is the transport-layer half of the same exposure.
- AUN-004 (SMS budget) — same endpoint.
- Area 05 (platform infra) owns `IPRateLimitMiddleware` itself.

## Re-audit 2026-11-28
Still valid (`internal/server/router.go:245-269, 303-308`). Extra evidence on the email-verification OTP: a successful guess sets `is_email_verified = true` and moves a `pending` account to `active` (`internal/authn/service_email_verification.go:295-300`), so brute-forcing the 6-digit code (`:25`, TTL 1 h or the tenant's `verification_token_ttl_hours`, `:28, 163-166`) both activates a squatted account and produces an `email_verified=true` claim that relying parties trust. The SMS-login group also lacks the 1 MB / 30 s group middleware every other credential group sets (`internal/authn/routes.go:166-175`).

## Fix 2026-11-28
Commit b0760f2e. `internal/server/router.go`: email verification and magic link now mount inside the strict `authRateLimit` group (10/min per IP) with IP restriction, maintenance and tenant-status gates. Email verification previously had none of these. SMS login already had the limiter at HEAD. It now also gets the 1 MB / 30 s group limits (`internal/authn/routes.go`).
- Email-verification attempt cap: verify failures are counted per address (AUN-002), so 5 wrong codes lock that address for 30 min. That gives about 10 guesses per hour against the 10^6 space, in place of a `failed_attempts` column on `user_tokens`. The outstanding token itself is not invalidated.
- Test: `TestPublicRouterCredentialRoutesCarryTheStrictIPLimit` (all 10 credential paths return 429 by the 11th request). The email-verification and magic-link cases fail without the fix.
