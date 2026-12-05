# ECO-030: The JS SDK persists access and refresh tokens in `sessionStorage` by default, where any XSS can read them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-sdk-javascript `src/storage.ts`, `src/oauth.ts`, `docs/browser-auth.md`, `docs/security.md` |
| Standard | OAuth 2.0 for Browser-Based Apps (draft-ietf-oauth-browser-based-apps) §8 (token storage); OWASP HTML5 Security Cheat Sheet |

## Summary
In bearer mode (the only mode that works cross-domain, see ECO-014), `OAuthClient` defaults to `sessionTokenStore()`, which writes the whole `TokenSet`, including the long-lived refresh token (7–30 days by default), into `sessionStorage`. Any injected script on the app's origin can read it and refresh indefinitely from anywhere. `sessionStorage` does not survive tab close, so it is also a poor fit for the "stay logged in" UX that refresh tokens exist for. The common safe default (e.g. the Auth0 SPA SDK) is in-memory storage with rotation, and optional persistence only behind an explicit opt-in.

## Evidence
`maintainerd-sdk-javascript/src/oauth.ts:83`: `this.store = config.store ?? sessionTokenStore()`.

`maintainerd-sdk-javascript/src/storage.ts:27-43`:
```ts
/** Persists tokens in sessionStorage (cleared when the tab closes). */
export function sessionTokenStore(key = 'maintainerd.tokens'): TokenStore {
  ...
  set(tokens) { if (tokens) sessionStorage.setItem(key, JSON.stringify(tokens)) ...
```
`maintainerd-sdk-javascript/docs/browser-auth.md:141-155` presents this as the default without an XSS caveat.

## Impact / failure scenario
A single XSS in an integrator's SPA becomes a long-lived account takeover (refresh token exfiltration), rather than a session-bound one.

## Root cause
Persistence was chosen for reload convenience.

## Recommended fix
- Default to `memoryTokenStore()`. Restore a session after reload via silent auth or a refresh token held in memory only. Make `sessionTokenStore` an explicit opt-in with a documented risk note.
- Recommend a BFF for high-value apps. Mention DPoP-bound refresh tokens (auth supports RFC 9449) as the hardening path once the CORS allow-list permits `DPoP` (ECO-016).

## Acceptance criteria
- [ ] The default construction stores nothing in Web Storage.
- [ ] The docs carry a storage-trade-off section.

## Tests to add
- `oauth.test.ts`: the default store is memory, and no `sessionStorage.setItem('maintainerd.tokens', …)` occurs.

## Related
ECO-013, ECO-014, ECO-016.

## Fix 2026-12-02
- JS `src/oauth.ts`: the default bearer-mode store is `memoryTokenStore()`; `sessionTokenStore()` stays available as an explicit opt-in. The profile store (display metadata only) is unchanged.
- Docs: `docs/browser-auth.md` storage section (trade-off: reload loses tokens, next login is usually silent SSO; sessionStorage is readable by XSS; BFF for high-value apps), `docs/configuration.md`, `docs/security.md`, README.
- Test: `oauth.test.ts` `keeps tokens in memory by default, not sessionStorage (ECO-030)`; it failed before the fix.
- Behaviour change for integrators: a page reload now needs a new `login()` unless they pass `store: sessionTokenStore()`.
