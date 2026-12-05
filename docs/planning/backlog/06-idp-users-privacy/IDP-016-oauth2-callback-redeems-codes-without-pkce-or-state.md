# IDP-016: `/federation/oauth2/callback` redeems any upstream authorization code with maintainerd's client secret — no `state`, no PKCE, no browser binding (code-injection oracle)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`ExchangeOAuth2Code`), `internal/idp/handler_federation.go` |
| Standard | RFC 9700 §2.1.1 & §4.5 (PKCE required to prevent authorization code injection, also for confidential clients); RFC 6749 §10.12 (CSRF/`state`); draft-ietf-oauth-browser-based-apps (BFF must hold state/PKCE) |

## Summary
The public endpoint takes `{provider_identifier, code, redirect_uri, client_id}` from an unauthenticated caller and exchanges the code at the upstream token endpoint using the provider's **confidential client secret**, then mints a full maintainerd session for whoever the upstream says the code belongs to. maintainerd never generated a `state` or PKCE verifier for this flow, so it cannot tell whether the code was issued to the caller's browser. Any authorization code for the upstream client that leaks (Referer, logs, proxy, mis-registered redirect, a LinkedIn broker leg that runs without PKCE) can be injected by an attacker to sign in as the victim. The browser broker (`/authorize?idp_hint`) and the settings-link flow already do this correctly with server-held state + PKCE + nonce.

## Evidence
`internal/idp/handler_federation.go:72-83` — body fields only, no session/state.
`internal/idp/service_federation.go:545-556`
```go
oauth2Cfg := &oauth2.Config{
	ClientID:     idp.ProviderClientIDOrEmpty(),
	ClientSecret: clientSecret,
	RedirectURL:  req.RedirectURI,          // caller-supplied, not checked against our registrations
	Endpoint: oauth2.Endpoint{ TokenURL: resolveTokenEndpoint(ctx, idp.IssuerOrEmpty(), cfg), … },
	Scopes: cfg.Scopes,
}
tok, err := idpOAuth2Exchange(ctx, oauth2Cfg, req.Code)   // no code_verifier
```
Then userinfo → `provisionUser`/existing user → `generateTokens` (`:568-650`). No first-party frontend calls this endpoint (`grep` of `web/identity` and `web/console` finds no use), so it exists only as a public API.
Compare `internal/oauth/service_broker.go:109-131` (state + nonce + S256 PKCE persisted server-side).

The endpoint also bypasses the provider registry used by the broker (`fetchUserinfoClaims`/`profileFor`): GitHub's verified-email augmentation and Twitter/Facebook normalization are skipped, and for OIDC providers the default userinfo URL `issuer + "/userinfo"` (`:537-540`) is wrong for most providers (e.g. Google), so the endpoint is also functionally unreliable.

## Impact / failure scenario
Authorization-code injection → account takeover for any leaked upstream code that the upstream will redeem without a verifier (codes from this endpoint's own flows, LinkedIn broker codes, providers that don't enforce PKCE binding). Also provides a public oracle that spends the provider's client secret on attacker-supplied codes.

## Root cause
A "generic OAuth2 connector" endpoint was kept after the server-side broker was introduced; it delegates all CSRF/injection protection to an unspecified frontend.

## Recommended fix
1. Remove the endpoint (the broker covers OAuth2-only providers via `profileFor(...).oauth2Only`), or
2. Replace it with a two-step API: `POST /federation/oauth2/start` returns the authorize URL and stores `state`, PKCE verifier and nonce server-side bound to a `__Host-` cookie; the callback requires the matching `state` + cookie and redeems with the stored verifier (i.e. reuse `StartBroker`/`HandleCallback`).
3. Validate `redirect_uri` against the client's registered URIs, and route claims through `fetchUserinfoClaims` so provider quirks apply.

## Acceptance criteria
- [ ] No endpoint redeems an upstream code without a server-generated `state` and PKCE verifier bound to the caller.
- [ ] `redirect_uri` is validated against registered URIs.
- [ ] Provider normalization is identical to the broker path.

## Tests to add
- Handler/service test: callback without a valid server-issued state → 400, no upstream call made.
- Code redeemed with stored verifier; mismatched cookie → refused.

## Related
- IDP-015 (sibling unauthenticated exchange endpoint), IDP-011 (outside tenant gates).
- Area 02 (OAuth flows) — broker PKCE omission for LinkedIn.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** `POST /federation/oauth2/callback` is removed, with `FederationService.ExchangeOAuth2Code`, its handler, `FederationOAuth2CallbackDTO` and their tests (recommendation 1). Nothing in `web/identity`, `web/console` or the SDKs called it. The broker (`/authorize?idp_hint`) covers OAuth2-only providers with server-held state, nonce and PKCE.
**Test:** `TestFederationPublicRoute` asserts the route no longer matches. `docs/features/federation.md` is updated.
