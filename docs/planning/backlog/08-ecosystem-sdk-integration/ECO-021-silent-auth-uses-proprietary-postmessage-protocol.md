# ECO-021: Silent authentication (`prompt=none` in an iframe) answers with a proprietary `postMessage` instead of a redirect, so standard silent-renew and `checkSession` time out

> 🔁 **Duplicate of [OAU-013](../02-oauth-oidc-flows/OAU-013-authorize-errors-and-prompt-none-never-reach-redirect-uri.md)** (lead review 2026-10-15). Fix and track on OAU-013; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [OAU-013](../02-oauth-oidc-flows/OAU-013-authorize-errors-and-prompt-none-never-reach-redirect-uri.md) |
| Type | Spec compliance · Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-auth `web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx`, `internal/oauth/handler_discovery.go`; maintainerd-sdk-javascript `src/oauth.ts` |
| Standard | OIDC Core §3.1.2.1 (`prompt=none`) and §3.1.2.5/§3.1.2.6 (responses delivered to `redirect_uri`); OAuth 2.0 Multiple Response Types (`response_mode`) |

## Summary
When the hosted `/authorize` page runs inside an iframe with `prompt=none`, it does not navigate the iframe to `redirect_uri?code=…` or `?error=login_required`. It posts `{type: 'maintainerd:oauth:silent', state, redirect_uri|error}` to `window.parent` and stops. Standard libraries (oidc-client-ts `signinSilent`, angular-auth-oidc-client, MSAL-style hidden-iframe flows) load the authorize URL in an iframe and wait for the iframe to reach their `silent_redirect_uri` page. That never happens, so they time out after 10s. Discovery advertises only `response_modes_supported: ["query"]`, so this behaviour is neither standard nor discoverable. Only maintainerd's own consoles implement the private message. The public JS SDK has no silent renew at all.

## Evidence
`maintainerd-auth/web/identity/src/pages/oauth/authorize/OAuthAuthorizePage.tsx:48-62,125-127`:
```ts
const postSilentResult = (message: { redirect_uri?: string; error?: string }): boolean => {
  if (searchParams.get('prompt') !== 'none' || window.parent === window) return false
  ...
  window.parent.postMessage({ type: 'maintainerd:oauth:silent', state: ..., ...message }, targetOrigin)
  return true
...
if (result.redirect_uri) {
  if (postSilentResult({ redirect_uri: result.redirect_uri })) return
  window.location.assign(result.redirect_uri)
```
`maintainerd-auth/internal/oauth/handler_discovery.go:49`: `ResponseModesSupported: []string{"query"}`.

The private consumer: `maintainerd/web/console/src/auth/oauthClient.ts` (`trySilentAccessToken`, which listens for `type: 'maintainerd:oauth:silent'`).

## Impact / failure scenario
A third-party SPA using oidc-client-ts with `automaticSilentRenew` loses its session every access-token lifetime and gets console errors ("Frame window timed out"). Developers have to switch to refresh tokens (which then hit ECO-013 when using the JS SDK) or reverse-engineer the private message.

## Root cause
Silent auth was built for the first-party console. A redirect inside the iframe would also work for the console, but the private channel was chosen and then became the only behaviour.

## Recommended fix
- Default to the standard behaviour: for `prompt=none` in an iframe, `window.location.assign(redirect_uri)` with `code`/`error` (`login_required`, `consent_required`, `interaction_required`) and `state`.
- If the postMessage variant is still wanted, gate it on an explicit `response_mode=web_message` (a de-facto standard used by Auth0 and Okta), advertise it in `response_modes_supported`, and use the conventional `{type: 'authorization_response', response: {...}}` shape.
- Document third-party cookie limitations: silent iframe auth fails under Safari ITP and Chrome 3PCD, so recommend refresh-token rotation.

## Acceptance criteria
- [ ] oidc-client-ts `signinSilent()` succeeds against a live identity session and returns `login_required` otherwise.
- [ ] The core console still works, via the standard path or `response_mode=web_message`.

## Tests to add
- An identity SPA unit test: `prompt=none` in an iframe navigates to `redirect_uri` unless `response_mode=web_message`.

## Related
ECO-001, ECO-013.
