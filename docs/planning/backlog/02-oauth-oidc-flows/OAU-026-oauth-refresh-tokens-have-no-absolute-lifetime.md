# OAU-026: OAuth refresh-token families have no absolute lifetime and ignore the bound session's expiry

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeRefreshToken`, in-flight file), `internal/oauth/model_refresh_token.go`, `internal/secpolicy` (session policy) |
| Standard | RFC 9700 §4.14.2 (refresh tokens should expire; rotation does not replace a maximum lifetime), OWASP ASVS 3.3.2 |

## Summary
Every rotation creates the successor with `ExpiresAt = now + refresh TTL` (7 days by default), so a refresh-token family used at least weekly lives forever. Nothing records the family's start time, and the refresh grant never looks at the `user_sessions` row the family is bound to, so the tenant's `absolute_timeout_hours` (default 24 h) and idle timeout — which the first-party authn refresh enforces — do not apply to OAuth refresh. The plan states "idle + absolute session timeouts honored at refresh", which is true only for the authn path.

## Evidence
`internal/oauth/service_token.go:520-536` (rotation):
```go
newToken := &OAuthRefreshToken{
    TokenHash: rtHash,
    FamilyID:  storedToken.FamilyID,
    ...
    ExpiresAt: time.Now().Add(rtTTL),
```
`exchangeRefreshToken` (`:356-570`) never queries `user_sessions` for `storedToken.UserSessionUUID`. `internal/oauth/model_refresh_token.go:15-41` has no family-start/absolute-expiry field. Tenant policy: `internal/secpolicy/defaults_setting.go:46` (`absolute_timeout_hours: 24`), `validation_setting.go:452-455`. `internal/platform/jwt/jwt.go:29` — `RefreshTokenTTL = 7 days`.

## Impact / failure scenario
A stolen refresh token that the attacker keeps rotating (or a forgotten integration) retains access indefinitely, beyond any tenant session policy; compliance requirements for maximum session length (e.g. 24 h re-authentication) are silently unmet for every OAuth app.

## Root cause
Rotation was implemented as a sliding window only; no absolute bound and no link back to session policy.

## Recommended fix
Store `family_created_at` (or `absolute_expires_at`) on the family (edit migration `062` in place), set successor `ExpiresAt = min(now + ttl, absolute_expires_at)`. Add a per-tenant/client `refresh_token_absolute_lifetime` (Auth0-style), defaulting to e.g. 30 days for `offline_access` and to the session's absolute timeout for session-bound (non-offline) families; refuse refresh for session-bound families whose session is revoked/expired. Document the offline_access trade-off.

## Acceptance criteria
- [ ] A family cannot be refreshed past its absolute lifetime regardless of rotation frequency.
- [ ] Session-bound (non-offline) families stop refreshing when their session expires or is revoked.
- [ ] Policy is configurable and documented.

## Tests to add
- Service test: rotation near absolute expiry caps `ExpiresAt`; refresh after absolute expiry → `invalid_grant`.
- Session revoked/expired → `invalid_grant` for session-bound family.

## Related
OAU-005 (status/session checks), OAU-016 (rotation race). Area 03 (session policy).

## Fix 2026-11-28
- New column `oauth_refresh_tokens.absolute_expires_at` (migration 062 edited in place + model). A new family gets `now + AbsoluteTimeoutSeconds` from the effective session policy (tenant `absolute_timeout_hours`, client `session_absolute_timeout` override, so it is configurable). Rotation copies it and caps each successor's `expires_at` at it (`refreshExpiry`).
- Session-bound families already stop with their session (TOK-020 session check on refresh); this bounds the sessionless ones (device/CIBA, OAU-009).
- Rows minted before the column exist have NULL and keep the old sliding behaviour until they expire.
- DB: `ALTER TABLE oauth_refresh_tokens ADD COLUMN absolute_expires_at TIMESTAMPTZ;`
- Tests: `TestRefreshFamily_AbsoluteLifetime/*`. Both failed before the fix (model field added first).
