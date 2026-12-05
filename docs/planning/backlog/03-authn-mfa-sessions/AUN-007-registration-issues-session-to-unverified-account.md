# AUN-007: Registration mints a full access/ID/refresh token set and a session for an account the tenant policy left pending and unverified

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance · Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_register.go`, `internal/authn/handler_register.go`, `internal/secpolicy/registration_policy.go` |
| Standard | OWASP ASVS v4 V2.1.x / V3.2.1; OIDC Core §5.1 (`email_verified`) |

## Summary
When a tenant requires email verification (the default), `RegisterPublic` creates the user with `status = pending` and `is_email_verified = false`, then unconditionally falls through to `generateTokenResponse`, which creates a `user_sessions` row and mints access, ID and refresh tokens. The handler sets them as cookies. The account is simultaneously "not yet allowed to exist" and "holding a live credential set".

## Evidence

Status and verification flag are correctly set from policy — `internal/authn/service_register.go:522`
```go
		newUser := &User{
			...
			Status:            registrationInitialStatus(regPolicy, email),
			IsEmailVerified:   false,
```
with `registrationInitialStatus` returning `pending` whenever verification is required and an email was supplied (`service_register.go:875` → `internal/secpolicy/registration_policy.go:95`), and `require_email_verification` defaulting to true (`registration_policy.go:36`).

Token issuance is unconditional — `service_register.go:610`
```go
	if email != nil && *email != "" && needEmailVerification && s.emailVerificationSvc != nil {
		if _, err := s.emailVerificationSvc.SendVerificationEmail(...); err != nil { ... }
	}
	span.SetStatus(codes.Ok, "")
	return s.generateTokenResponse(ctx, userIdentitySub, createdUser, Client)
```
`generateTokenResponse` (`:826`) enforces the concurrent-session limit, creates the session row, and mints the triple with `amr=["pwd"], acr=1`. The handler delivers them (`handler_register.go:150` — `resp.CreatedWithCookies`). The invite path does the same (`:823`) but is defensible there, since the invite proves the mailbox.

Compare the login path, which refuses the same account: `service_login.go:333` returns `email is not verified` for `status == pending`, and `enforceLoginEmailVerification` (`:163`) blocks it under policy. So the product's own rule is "a pending account may not authenticate" — registration simply skips it.

The request-path status gate also rejects the token on the very next call: `userStatusGrantsAccess` 401s anything whose status is not `active` (`internal/platform/middleware/user_middleware.go:144`), and `userService.FindBySubAndClientID` returns nil for a non-active user (`internal/user/service_user.go:2194`).

## Impact / failure scenario
- **Credentials exist for an unproven identity.** The refresh token in particular is long-lived and survives in the response body (see AUN-008) and in cookies; it is bound to a session the user was never supposed to have. Any resource server that validates the JWT signature/claims without calling back into this IdP (the normal pattern for `aud`-scoped first-party APIs) will accept it, because the status gate lives only in this server's middleware.
- **A tenant's `require_email_verification` control is partially theatre** — it stops the *second* request, not the first token.
- **Functional noise:** the SPA receives cookies plus a 201, then immediately gets 401 "This account is no longer active" on `/account`, which is the confusing behaviour that the `invalidateUserContextCache` work-around in `service_email_verification.go:336` was written to paper over.
- `user_sessions` accumulates rows for accounts that may never verify; the concurrent-session limit is spent on them.

## Root cause
The registration flow treats "create the user" and "sign the user in" as one indivisible step, with no branch for the policy outcome it just computed two blocks earlier.

## Recommended fix
- When `registrationInitialStatus` returns `pending` (or the policy requires verification and the address is unverified), return a verification-required DTO — no session row, no tokens, no cookies — mirroring how login returns `RequirePasswordChange` without an access token (`service_login.go:159`).
- Keep issuing tokens only when the account is created `active` (auto-confirm / verification not required) and for the invite path, where the invite already proved the mailbox.
- Have the identity SPA route a verification-required registration straight to `/register/verify-email` instead of relying on the subsequent 401.

## Acceptance criteria
- [ ] With `require_email_verification = true` and an email supplied, `POST /register` returns no `access_token` / `refresh_token` / `id_token`, sets no auth cookies, and creates no `user_sessions` row.
- [ ] The response carries an explicit, machine-readable "verification required" marker the SPA can branch on.
- [ ] With `auto_confirm_enabled = true` (or verification not required) the existing token-issuing behaviour is unchanged.
- [ ] Invite registration is unchanged.

## Tests to add
- `internal/authn/service_register_test.go`: policy requires verification → DTO has empty tokens and the session service is never called.
- `internal/authn/service_register_test.go`: auto-confirm → tokens issued and session created (regression guard).
- `internal/authn/handler_register_test.go`: no `Set-Cookie` on the verification-required response even with `X-Token-Delivery: cookie`.

## Related
- AUN-008 (tokens echoed in the body in cookie mode) — compounds the exposure of the refresh token minted here.
- Area 04 (user management) owns `registrationInitialStatus` policy semantics.

## Fix 2026-11-28 (sweep)
- `RegisterPublic` (`internal/authn/service_register.go`) returns `{email_verification_required: true}` with no tokens and no `user_sessions` row when the account was created `pending` (policy requires email verification and an email was given). The verification email is still sent. The handler answers 201 without cookies (`handler_register.go`). Token fields of `RegisterResponseDTO` are `omitempty`.
- Preserved: auto-confirm / verification-off registrations and invite registration still sign the user in.
- Identity SPA: `RegisterForm.tsx` routes that answer to `/email-verification` (the page login already uses for unverified accounts; it verifies publicly and then sends the user to sign in). Not type-checked or run (no npm).
- Tests: `TestRegisterService_RegisterPublic_PendingAccountGetsNoTokens` (failed without the fix), `TestRegisterHandler_RegisterPublic_VerificationRequiredSetsNoCookies`. `success with email and phone` now sets `require_email_verification:false` (it asserted tokens under the default verification-required policy, i.e. the bug).
