# OAU-011: The refresh grant drops the audience authorized at /authorize, so refreshed access tokens are addressed to the client instead of the API

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeRefreshToken`, `generateTokens`, in-flight file), `internal/oauth/model_refresh_token.go`, migration `062_create_oauth_refresh_tokens_table.go` |
| Standard | RFC 8707 §2.2 (resource on refresh requests), RFC 6749 §6, RFC 9068 §3 |

## Summary
Commit `67847723` bound the authorize-time `audience` to the authorization code so the first token is addressed to the API (the Auth0 model the code comments cite). The refresh token row has no audience column, and the refresh grant resolves the audience only from the refresh request's own `audience`/`resource` parameters. Standard SPA libraries do not resend `audience` on refresh, so from the first refresh onward the access token's `aud` falls back to the client_id and (with the in-flight change) the `permissions` claim disappears.

## Evidence
`internal/oauth/model_refresh_token.go:15-41` — no audience field. `internal/oauth/service_token.go:312-320` (code grant) uses `authCode.Audience`; the refresh grant does not:
```go
// service_token.go:502-507
apiAudience, audErr := resolveRequestedAudience(s.db, client, req.Audience, req.Resource)
...
result, oerr = s.generateTokens(ctx, sub, user, client, scope, nil, req.DPoPThumbprint, false, storedToken.UserSessionUUID, apiAudience)
```
`generateTokens` (`:984-991`) falls back to `aud = client.Identifier` when `apiAudience == ""`; the in-flight `permissionNamesForAudience` (`:1013-1022`, `:1298+`) returns nothing without an audience. The new rotated row (`:520-536`) does not carry an audience either.

## Impact / failure scenario
SPA using oidc-client-ts / Auth.js with `audience=https://api.example` on /authorize: first access token `aud=https://api.example` works; 15 minutes later the silent refresh returns `aud=<client_id>` without `permissions` → API rejects every call (401/403) until the user re-logs in.

## Root cause
Audience binding was added to codes but not propagated to the refresh-token family.

## Recommended fix
- Add `audience` (nullable) to `oauth_refresh_tokens` by editing `062_create_oauth_refresh_tokens_table.go` in place (create-only migration rule) and the model; set it from the code's audience when the family is created and copy it on rotation (like `DPoPJKT` / `UserSessionUUID`).
- On refresh: no `audience`/`resource` → use the stored audience; a requested target must equal the stored one (or be an RFC 8707 down-selection among originally granted resources) else `invalid_target`; still re-verify `client_apis` so a revoked grant stops issuance.
- Apply the same to device/CIBA once they mint refresh tokens (OAU-009).

## Acceptance criteria
- [ ] Code issued with `audience=X` → every refreshed access token has `aud=X` and the same permissions semantics.
- [ ] Refresh with a different `audience` → `invalid_target`.
- [ ] Revoking the client→API grant makes the next refresh fail with `invalid_target`.

## Tests to add
- Service test: code with audience → refresh without audience → `aud` unchanged; rotation preserves it.
- Mismatched audience on refresh → `invalid_target`.

## Related
OAU-006 (broker path loses audience), OAU-018 (PAR loses audience), OAU-027 (in-flight permissions claim).

## Fix 2026-11-28 (uncommitted)
- `oauth_refresh_tokens.audience` column (migration 062, edited in place) and `OAuthRefreshToken.Audience`.
- The code grant stores the authorized API audience on the new refresh token; the refresh grant reuses it when the request names none, refuses a different one (`invalid_target`), re-verifies the client→API grant, and carries it to the rotated token (`internal/oauth/service_token.go`).
- Tests: `internal/oauth/service_token_audience_test.go` (`TestExchangeRefreshToken_Audience`); each fails when the reuse line is removed.
- Still open: `permissions` on refresh are re-resolved from the same audience (unchanged); PAR / broker paths (OAU-018, OAU-006) not touched.

## Fix 2026-11-28 (sweep)
- Not changed. PAR and broker paths carrying the audience are tracked in OAU-018 / OAU-006.

## Fix 2026-11-28 (sweep 4)
- Re-verified on HEAD: the refresh grant keeps the authorized audience (earlier fix), PAR stores and returns it (OAU-018), and the broker leg stores it on `oauth_broker_sessions.app_audience` and puts it back on the code (OAU-006), and the federated-MFA detour resumes `/authorize` with `audience` in `return_to`. Nothing left on this ticket.
