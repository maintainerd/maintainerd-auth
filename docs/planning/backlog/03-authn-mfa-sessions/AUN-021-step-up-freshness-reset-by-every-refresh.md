# AUN-021: Step-up "freshness" is measured from the access token's issue time, so every refresh makes an old MFA look fresh again

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Spec compliance |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/mfa/handler_mfa.go`, `internal/platform/middleware/jwt_middleware.go`, `internal/authn/service_refresh.go`, `internal/authn/token_helper.go`, `internal/platform/jwt/jwt.go` |
| Standard | NIST SP 800-63B §4.2.3/§7.2 (reauthentication); OWASP ASVS v4 V2.x / V3.7.1 (re-auth before sensitive actions); OIDC Core §2 (`auth_time` = time of authentication) |
| Found | Re-audit 2026-11-28 |

## Summary
Destructive and additive MFA actions (reset all MFA, delete a passkey, regenerate backup codes, enrol a new factor, change email under policy, admin reset of another user's MFA) require a step-up that is both `acr=2` and "fresh" — `now - iat <= step_up_ttl`. But `iat` is the access token's issue time, and refresh deliberately copies `acr` from the refresh credential into a brand-new access token with `iat = now`. One MFA at login therefore keeps producing "fresh" step-ups for the life of the session, and the freshness window never applies.

## Evidence
- Freshness from `iat`: `internal/mfa/handler_mfa.go:119-131` (`claims.Iat`), `internal/platform/middleware/jwt_middleware.go:238-263`.
- Refresh copies acr/amr: `internal/authn/service_refresh.go:147-162`; refresh credentials carry ACR "preserving the step-up level across token rotation" (`internal/platform/jwt/jwt.go` `RefreshTokenOptions`, `internal/authn/token_helper.go:165-170`); MFA login mints the set at acr=2 (`internal/authn/service_login.go:1265`).
- New access token gets `iat = now`: `internal/platform/jwt/jwt.go:491, 513`.
- The ID token minted on refresh gets `auth_time = now` because no AuthTime is passed (`token_helper.go:139-151`; fallback at `jwt.go:706-722`).
- Intended meaning of the gate: `internal/mfa/routes.go:83-93` ("an enrolled factor on the account is not proof the caller possesses it").

## Impact / failure scenario
A stolen refresh credential or hijacked cookie session from an MFA login can, hours later, call `/mfa/reset`, delete passkeys, regenerate backup codes or change the email — the exact actions the fresh step-up exists to protect. An admin console session can reset other users' MFA without re-proving. Relying parties that use `max_age`/`auth_time` are told the user just authenticated.

## Root cause
Two separate facts — "this session reached acr=2" and "the user proved a factor recently" — are both read from token fields, and only the first survives refresh correctly.

## Recommended fix
Carry the real authentication / step-up time through rotation (for example an `auth_time` claim on access and refresh credentials, or a `stepped_up_at` on the session row, set only by MFA login and `/mfa/step-up/verify`) and measure freshness from it in both guards; pass it as `IDTokenParams.AuthTime` on refresh. Keeps: acr=2 surviving refresh (the session's assurance level, which other checks rely on), the per-tenant step-up TTL, and the bootstrap rule for first enrolment.

## Acceptance criteria
- [ ] Login with MFA, wait past the step-up TTL, refresh, call `/mfa/reset` → 403 `step_up_required`.
- [ ] After `/mfa/step-up/verify` the same call succeeds until the TTL passes, across refreshes.
- [ ] ID token `auth_time` after refresh equals the original authentication time.

## Tests to add
- `internal/mfa/handler_mfa_test.go`: acr=2 token with recent `iat` but old auth time → 403.
- `internal/authn/service_refresh_test.go`: refreshed tokens keep the original auth time.

## Related
- TST-009 row 4 (`SelfResetMFA` with stale step-up) would not catch this, since it builds the token directly.
- AUN-001 — the other way to obtain acr=2 without the factor.

## Fix 2026-11-28
**What changed**
- `internal/platform/jwt/jwt.go`: `AccessTokenOptions.AuthTime` and `RefreshTokenOptions.AuthTime` stamp an `auth_time` claim (omitted when zero).
- `internal/platform/middleware/jwt_middleware.go`: `JWTClaims.AuthTime` is parsed from `auth_time`. New `StepUpIsFresh` measures freshness from `auth_time` and fails closed when it is absent. `RequireStepUp` and `mfa.callerSteppedUp` (`RequireFreshStepUp`, `RequireStepUpForNewFactor`, `RequirePolicyStepUp`) both use it, so they cannot drift apart.
- `internal/authn`: fresh logins (`tokenAuthContextWithPolicy`: password, MFA, register, SMS) stamp `AuthTime = now` on the access, refresh and ID tokens. `RefreshToken` carries the refresh token's `auth_time` unchanged into all three tokens, so the ID token's `auth_time` is no longer reset. A legacy refresh token with no `auth_time` yields tokens without it, so step-up re-challenges.
- `internal/mfa/service_mfa.go`: `VerifyStepUp` stamps `AuthTime = now` on the elevated token.
- `internal/oauth/service_token.go` (one line): OAuth access tokens carry the session row's `auth_time`, so console sessions get the right freshness window rather than a permanent re-challenge.

**Preserved**: acr=2 still survives refresh, the per-tenant step-up TTL, the first-enrolment bootstrap, and the console/identity UX. Both apps answer 403 `step_up_required` with the step-up dialog and retry once with the elevated token.

**Deviation / left open**
- Acceptance criterion 2 ("succeeds across refreshes after step-up") is not met as worded. The step-up response returns no refresh token, so a refresh re-derives `auth_time` from the login. The result fails safe: the user is prompted again. Neither frontend reuses the elevated token past its one retry, so the UX does not change.
- `internal/oauth/service_authorize.go:298` still measures step-up freshness from `iat`. That belongs to the OAuth owner.
- The gRPC step-up check (`internal/server/grpc_interceptors.go:273`) checks acr only, with no freshness. It is out of scope here.

**Tests**: `TestRequireStepUp` (stale `auth_time` with recent iat returns 403; missing `auth_time` fails closed), `TestMFAHandler_RequireFreshStepUp`/`TestMFAHandler_RequireStepUpForNewFactor` stale cases (now recent iat with old auth_time), `TestRefreshToken/refresh_keeps_the_original_auth_time_and_acr`, `TestRefreshToken/refresh_of_a_token_without_auth_time_does_not_invent_a_fresh_one`, `TestAuthTimeClaim_AccessAndRefresh`, the `VerifyStepUp` AuthTime assertion, and `TestJWTAuthMiddleware_ContextValues` (auth_time parse).

**Lead review 2026-11-28:** still open: `internal/oauth/service_authorize.go:298` (`max_age`/`acr` freshness) still measures from `iat`; the gRPC step-up check (`internal/server/grpc_interceptors.go:273`) checks `acr=2` only, not freshness. Step-up test fixtures in idp, iam and secpolicy now pass `AuthTime`.

## Fix 2026-11-28 (gRPC)
Commit ebca8347. The gRPC step-up gate (`internal/server/grpc_interceptors.go`) now parses `auth_time` and requires `middleware.StepUpIsFresh(claims, DefaultStepUpTTLSeconds)` as well as acr=2. It fails closed without `auth_time`, the same as HTTP `RequireStepUp`. `defaultStepUpTTLSeconds` is exported as `DefaultStepUpTTLSeconds`.
- Test: `TestGRPCInterceptors_BasicBranches/step-up_denies_elevated_acr_with_stale_or_missing_auth_time`. It fails without the fix. The "allows" case now passes a fresh `AuthTime`.
- Left open: `internal/oauth/service_authorize.go:302` still measures from `iat`. Switching it to `auth_time` is one line, but it makes every authorize call by an MFA-required tenant more than 5 minutes after login answer `step_up_required`. That is a product and UX change in the OAuth owner's area, so it was not made here.

## Fix 2026-12-03
The remainder is closed: `internal/oauth/service_authorize.go` tenant/client step-up (`RequiredACR=2`) freshness now uses `middleware.StepUpIsFresh(claims, mfaPolicy.StepUpTTLSeconds())` (auth_time, fails closed without it) instead of `claims.Iat`. The UX concern from the 2026-11-28 note is handled end to end: the hosted login answers `step_up_required` at authorize with the in-place step-up and retries (UIX-103), and the step-up raises the session row so the code asserts acr 2. Test: `TestAuthorize_StepUpFreshnessUsesAuthTime` (fails with the iat check restored).
