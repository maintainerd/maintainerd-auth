# OAU-032: An ID token is minted for every authorization-code and refresh response, even when `openid` was not requested

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`generateTokens`, `buildIDTokenParamsWithPolicy`; in-flight file) |
| Standard | OIDC Core §3.1.2.1 / §3.1.3.3 (ID Token only for OpenID Connect requests, i.e. `scope` contains `openid`) |

## Summary
`buildIDTokenParamsWithPolicy` returns `nil` when the scope is empty, and `generateTokens` then substitutes empty params and signs an ID token anyway; there is no `openid` check anywhere on the path. Plain OAuth 2.0 clients (and refreshes of non-OIDC grants) receive an `id_token` containing profile data they never asked for, and the response deviates from what OIDC/OAuth libraries expect.

## Evidence
`internal/oauth/service_token.go:1036-1040` and `:1055`:
```go
idTokenParams := s.buildIDTokenParams(scope, client, roleNames(user))
if idTokenParams == nil {
    idTokenParams = &jwt.IDTokenParams{}
}
...
idToken, err := oauthTokenGenerateIDTokenWithContext(ctx, sub, issuer, identifier, providerID, profile, nonceStr, idTokenParams)
```
`:1208-1212` — `buildIDTokenParamsWithPolicy` returns nil only for an empty scope; a scope like `api:read` yields an ID token too.

## Impact / failure scenario
An OAuth-only integration requesting `scope=api:read` receives an ID token with the user's email/profile claims (data minimisation issue); strict libraries may try to validate an unexpected `id_token` (e.g. nonce checks) and fail.

## Root cause
ID-token issuance is unconditional in the shared minting helper.

## Recommended fix
Issue the ID token only when the granted scope contains `openid` (code grant and refresh); leave `IDToken` empty otherwise.

## Acceptance criteria
- [ ] `scope=api:read` → no `id_token` in the response.
- [ ] `scope=openid …` behaviour unchanged.

## Tests to add
- Service tests for code and refresh grants with and without `openid`.

## Related
OAU-009 (device/CIBA lack ID tokens where required), OAU-031 (UserInfo openid check).

## Fix 2026-11-28
- `generateTokens` signs the ID token only when the scope contains `openid` (code, refresh, and now device/CIBA). `hasScope` helper added.
- Test: `TestGenerateTokens_IDTokenOnlyForOpenID`. Failed before the fix.
