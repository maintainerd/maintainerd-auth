# ECO-013: The JS SDK's refresh is not single-flight, so concurrent API calls at token expiry trigger refresh reuse, which wipes the session and logs the user out

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code; server behaviour documented and implemented) |
| Mode | Both |
| Component | maintainerd-sdk-javascript `src/oauth.ts` (`getAccessToken`, `refresh`) |
| Standard | OAuth 2.0 Security BCP (RFC 9700) §4.14 refresh rotation; OAuth 2.1 §4.3.1 |

## Summary
`getAccessToken()` calls `refresh()` whenever the stored token is within 30s of expiry, with no in-flight de-duplication. A typical SPA screen fires several API calls at once. Each one starts its own `refresh_token` grant with the **same** refresh token. Auth rotates on first use and answers every later use inside the 10s grace window with `invalid_grant` ("the refresh token has already been used"). The SDK treats any refresh error as fatal and clears the token store, including the fresh tokens the winning call just saved. The user is bounced to login. Outside the grace window, the reuse also revokes the whole token family server-side. Transient network errors take the same path.

## Evidence
`maintainerd-sdk-javascript/src/oauth.ts:180-188`:
```ts
async getAccessToken(): Promise<string | null> {
  if (this.delivery === 'cookie') return null
  let tokens = this.store.get()
  if (!tokens) return null
  if (Date.now() < tokens.expires_at - 30_000) return tokens.access_token
  if (!tokens.refresh_token) return null
  tokens = await this.refresh(tokens.refresh_token)
```
`maintainerd-sdk-javascript/src/oauth.ts:250-276`. Any failure clears everything:
```ts
} catch {
  this.store.set(null) // refresh failed — force re-login
  this.profileStore.set(null)
  return null
}
```
`maintainerd-auth/internal/oauth/service_token.go:388-394`. An in-window duplicate returns an error and does not replay the response:
```go
if reuseInterval > 0 && storedToken.RevokedAt != nil && time.Since(*storedToken.RevokedAt) <= ... {
    return nil, apperror.NewOAuthInvalidGrant("the refresh token has already been used")
```
(Documented in `maintainerd-auth/docs/features/oauth2-oidc.md:89-90`.) Rotation is on by default (`rotate_refresh_tokens=true`).

## Impact / failure scenario
Users are randomly logged out when their access token expires (every 15 min by default) on any page that issues more than one API call. A flaky network does the same. This reads as "auth is broken" to integrators.

## Root cause
The SDK assumes refresh is idempotent. Auth's rotation-plus-reuse-detection makes it strictly single-use.

## Recommended fix
- Single-flight: hold a `refreshPromise` and have concurrent callers await it. Optionally coordinate across tabs with `navigator.locks.request('maintainerd-refresh', …)` when a shared store is used.
- On `invalid_grant`, re-read the store first: if another caller already rotated, use the new tokens. Clear only on a definitive failure, never on network errors (rethrow those).
- Optionally (server, area 02): within the reuse interval, return the same new token pair (idempotent replay), as Auth0 and Okta do.

## Acceptance criteria
- [ ] 5 parallel `getAccessToken()` calls on an expired token produce exactly one `/token` request and all receive the same new token.
- [ ] A network error during refresh does not clear the store.

## Tests to add
- `oauth.test.ts`: a concurrency test with a fetch mock that counts refresh calls, and a test for a refresh rejection followed by a stored-tokens re-check.

## Related
ECO-030 (refresh token storage). Area 02 (refresh reuse semantics).

## Fix 2026-12-02
- JS `src/oauth.ts`: `getAccessToken()` shares one in-flight refresh (`refreshing` promise), so parallel callers at expiry make one `/token` request and all get the new token. On a refresh failure it first re-reads the store and returns tokens another caller already rotated. It clears the session only when auth refused the refresh (a 4xx token-endpoint error, `TokenEndpointError` in `src/http.ts`); a network or 5xx error is rethrown and the session is kept.
- Docs: `docs/browser-auth.md`, README.
- Tests: `oauth.test.ts` `shares one refresh between parallel callers (ECO-013)` (5 callers, 1 refresh, the second use would get `invalid_grant`), `keeps the session when the refresh hits a network error (ECO-013)`. Both failed before the fix; `clears the session when a refresh fails` still passes.
- Not done: cross-tab `navigator.locks` (the default store is now per-tab memory, ECO-030) and server-side idempotent replay (area 02).
