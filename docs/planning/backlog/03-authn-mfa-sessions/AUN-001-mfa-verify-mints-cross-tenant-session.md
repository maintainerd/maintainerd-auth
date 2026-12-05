# AUN-001: The login MFA second step accepts any step-up challenge token and mints a full session for any client_id, in any tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Critical |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_login.go`, `internal/authn/handler_login.go`, `internal/mfa/service_mfa.go`, `internal/platform/jwt/jwt.go` (step-up challenge minting) |
| Standard | OWASP ASVS v4 V2.2.1 / V2.8.1, V3.3; OAuth 2.0 Security BCP (audience restriction of intermediate credentials) |

## Summary
`POST /login/mfa/verify` resolves the user from the challenge token's `sub` alone and never checks that the user belongs to the tenant of the `client_id` the caller supplied. Worse, the challenge token minted for an *authenticated* step-up ceremony (`POST /mfa/step-up/challenge`) is byte-for-byte the same token class as the one minted mid-login, so any logged-in user can obtain one and redeem it at the login endpoint. The result is a full access/ID/refresh token set plus a freshly auto-provisioned `user_identities` row inside a tenant the attacker never had an account in.

## Evidence

Challenge resolution does a global lookup by UUID, with no tenant or client predicate:

`internal/authn/service_login.go:1179`
```go
func (s *loginService) resolveMFAChallengeUser(challengeToken string) (*User, jwtlib.MapClaims, error) {
	claims, err := platformjwt.ValidateStepUpChallengeToken(challengeToken)
	...
	user, err := s.userRepo.FindByUUID(userUUID)
```

`CompleteMFALogin` then resolves the client from the caller-supplied `client_id` and issues a session — there is no `user.TenantID != clientTenantID(client)` check anywhere in the function:

`internal/authn/service_login.go:1214`
```go
	client, err = resolveClientForContext(ctx, s.clientRepo, clientID, tenantID)
	if err != nil || client == nil || client.Status != shared.StatusActive ||
		client.Domain == nil || *client.Domain == "" {
		return nil, apperror.NewUnauthorized("authentication failed")
	}
	amr, err := s.mfaAuthenticator.VerifyFactor(ctx, user.UserID, method, code, assertion)
	...
	identity, err := s.ensureUserIdentityForClient(ctx, user, client)
```

Every sibling flow has exactly this guard; only this one is missing it:
- `internal/authn/service_magic_link.go:238` — `if user.TenantID != clientTenantID(Client) { return apperror.NewUnauthorized(...) }`
- `internal/authn/service_reset_password.go:138` — same check
- `internal/authn/service_login.go:305` — password step 1 looks the user up *inside* `clientTenantID(client)`

`ensureUserIdentityForClient` does not reject an unknown user/tenant pair — it **creates** the missing identity under the target client's tenant:

`internal/authn/service_login.go:1010`
```go
	created, err := s.userIdentityRepo.Create(&UserIdentity{
		TenantID:           clientTenantID(client),
		UserID:             user.UserID,
		IdentityProviderID: *idpID,
		Provider:           shared.ProviderMaintainerd,
		Sub:                uuid.NewString(),
```

The two challenge-token classes are indistinguishable. Both come from the same generator with `typ: "step_up_challenge"`, `aud`/`iss` set to the server's own hostname, and no client/tenant/purpose claim (`internal/platform/jwt/jwt.go:1005`), and both are validated by the same `ValidateStepUpChallengeToken` (`jwt.go:1032`). The authenticated step-up issuer hands one to any signed-in acr=1 user with an enrolled factor (`internal/mfa/handler_mfa.go:493` → `internal/mfa/service_mfa.go:1092`), and the method list it carries (`buildStepUpMethods`, `handler_mfa.go:534`) satisfies `loginMFAMethodAllowed` on the login side (`service_login.go:1207`).

Causal chain:
1. Attacker registers (or already has) an account in any tenant that allows self-registration, and enrols TOTP — first-ever enrollment is deliberately reachable at acr=1 (`internal/mfa/handler_mfa.go:89`).
2. Attacker calls `POST /mfa/step-up/challenge` on their own session and receives a `step_up_challenge` JWT for their own `sub`.
3. Attacker calls `POST /api/v1/login/mfa/verify?client_id=<victim-tenant-client>` with that token plus a valid TOTP code. `client_id` values are public (the hosted login UI puts them in the URL) and the seeded `auth-identity` system client is explicitly accepted on the public surface (`internal/authn/service_client.go:143`).
4. `CompleteMFALogin` verifies the factor against the attacker's own user, auto-creates a `user_identities` row in the victim tenant, creates a `user_sessions` row with `tenant_id` = victim tenant, and mints access/ID/refresh tokens with `aud`/`client_id` = the victim tenant's client and the victim tenant's realm (`service_login.go:1257` → `generateTokenResponseWithAuth` → `token_helper.go:123`).

## Impact / failure scenario
Any user of any tenant (including a self-registered one) can mint a valid, session-backed token set for any other tenant's client, and permanently plant an identity row in that tenant. The minted token passes `JWTAuthMiddleware`, `UserContextMiddleware` and `SessionValidationMiddleware`, so the attacker is an authenticated principal of the victim tenant on every route that gates on authentication rather than a specific permission. Any relying party that trusts "a valid token from this issuer with `aud` = my client_id" — the normal contract for a first-party app behind this IdP — treats the attacker as one of its users. The planted identity also perturbs `mfaUserTenantID` (`internal/mfa/service_mfa.go:1929`, `ORDER BY tenant_id ASC LIMIT 1`), so the victim tenant's MFA policy can start governing the attacker's account or vice versa. This is a cross-tenant boundary break, i.e. the single worst outcome for a multi-tenant IAM product.

## Root cause
Two independent omissions that compound:
1. The challenge token is an unscoped bearer credential: no `tenant_id`, no `client_id`, no purpose discriminator separating "finish this login" from "elevate this existing session", and no binding to the login attempt that produced it.
2. `CompleteMFALogin` trusts the token's `sub` as the whole authorization decision and treats a missing identity for the target client as something to provision rather than something to refuse.

## Recommended fix
- Add a hard tenant binding in `CompleteMFALogin`: after resolving the client, reject when `user.TenantID != clientTenantID(client)` (mirroring `service_magic_link.go:238`).
- Stamp the issuing context into the challenge token and verify it on redemption: a `purpose` claim (`login_mfa` vs `step_up`), the `tenant_id` and `client_id` (or client UUID) the challenge was raised under, and reject at `/login/mfa/verify` when `purpose != "login_mfa"` or when the presented `client_id` differs from the one in the claim.
- Make `ensureUserIdentityForClient` fail closed on the MFA-completion path: auto-provisioning an identity is correct for a user already proven to belong to the tenant, never for one that is not.
- Consider binding the challenge to the browser (a `__Host-` httpOnly nonce cookie set at login step 1 whose hash is in the token), which also removes the cross-device replay of a challenge token.

## Acceptance criteria
- [ ] `POST /login/mfa/verify` returns 401 when the challenge token's user does not belong to the tenant of the supplied `client_id`, and creates no `user_identities` row.
- [ ] A challenge token issued by `POST /mfa/step-up/challenge` is rejected by `/login/mfa/verify` (and vice versa) on the `purpose` claim alone, before any factor verification.
- [ ] A challenge token issued for `client_id=A` is rejected when redeemed with `client_id=B`, even inside the same tenant.
- [ ] `ensureUserIdentityForClient` returns an error (no insert) when `user.TenantID != clientTenantID(client)`.
- [ ] No existing passing test in `internal/authn` regresses.

## Tests to add
- `internal/authn/service_login_mfa_test.go`: challenge for a user in tenant 1 redeemed with a client in tenant 2 → 401, `userIdentityRepo.Create` never called.
- `internal/authn/service_login_mfa_test.go`: a token minted with `purpose=step_up` is rejected before `VerifyFactor` is called (assert the mock authenticator is never invoked).
- `internal/mfa/service_mfa_test.go`: `VerifyStepUp` rejects a token minted with `purpose=login_mfa`.
- `internal/platform/jwt/jwt_test.go`: generated challenge tokens carry `purpose`, `tenant_id` and `client_id`; `ValidateStepUpChallengeToken` surfaces them.

## Related
- Area 02 (OAuth protocol flows) — the minted token set's `aud`/`iss`/realm selection lives in `token_helper.go` and is shared with the OAuth path.
- Area 04 (tenancy/clients) — `resolvePublicClient` accepting any tenant's `client_id` on the public surface with no subdomain cross-check is the other half of the blast radius; `middleware.ResolveRequestTenant` exists but is never consulted by the authn client-resolution path.
- AUN-003 (credential endpoints outside the strict rate limit) lowers the cost of probing `client_id` values.

## Fix 2026-11-28
**What changed**
- `internal/platform/jwt/jwt.go`: challenge tokens now carry a `purpose` claim. `GenerateStepUpChallengeToken[WithContext]` stamps `step_up`; the new `GenerateLoginMFAChallengeTokenWithContext` (replaces `GenerateStepUpChallengeTokenForAuthMethodWithContext`) stamps `login_mfa` plus `client_id` = the client's UUID. `ValidateStepUpChallengeToken` accepts only `step_up`; the new `ValidateLoginMFAChallengeToken` accepts only `login_mfa`. So `/mfa/step-up/verify` (which still uses `ValidateStepUpChallengeToken`) rejects login challenges, and the reverse.
- `internal/authn/service_login.go`: password, magic-link and SMS login mint the login challenge bound to the client they resolved (`loginMFAChallengeResponse`, `MagicLinkMFAChallenge`, `SMSMFAChallenge` now take the `*Client` instead of a tenant id). `resolveMFAChallengeUser` (verify, send-sms, send-email-otp, webauthn-begin) only accepts `login_mfa`. `CompleteMFALogin` refuses a challenge whose `client_id` is not the resolved client, before `VerifyFactor`. `ensureUserIdentityForClient` refuses (no insert) when `user.TenantID != clientTenantID(client)`.

**Preserved**: auto-provisioning a missing identity for a user who IS in the client's tenant (e.g. a client whose default IdP is Google), `primary_amr` for passwordless logins, the hosted login UI flow (it only round-trips the opaque challenge token with the same `client_id`), and the step-up UX.

**Deviation**: no separate `tenant_id` claim. The `client_id` binding already pins the tenant, and the hard tenant check uses `user.TenantID`, the authoritative value. A challenge minted before deploy (no `purpose`) is rejected; it lives only for the step-up TTL (minutes).

**Tests**: `TestCompleteMFALogin_ChallengeBinding` (cross-tenant refused with no identity created; step-up token refused before `VerifyFactor`; client A token refused at client B; bound token succeeds at acr=2) and `TestChallengeTokens_PurposeAndClientBinding` (jwt). Fixtures updated so test users sit in their client's tenant.
