# IDP-017: SAML sign-in is not brokered through `/authorize`; it returns the full credential set via an unbound one-time code (no client authentication, PKCE, consent, scopes or audience)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_saml.go` (`HandleSAMLResponse`, `ExchangeSAMLCode`), `internal/idp/handler_saml.go`, `internal/oauth/service_broker.go` (`StartBroker`) |
| Standard | RFC 6749 §4.1.3 (code bound to the client it was issued to), RFC 7636/RFC 9700 §2.1.1 (PKCE), OIDC Core §3.1 (authorization code flow) |

## Summary
OIDC/OAuth2 upstreams are brokered like Auth0/Keycloak connections: the app runs a normal `/authorize` → maintainerd code → `/oauth/token` flow and the upstream is an implementation detail. SAML is the exception: `/authorize?idp_hint=<saml>` is refused, and apps must call `/federation/saml/initiate` directly. The ACS then mints access/ID/refresh credentials immediately, parks the whole `LoginResponseDTO` in Redis under a random UUID for 5 minutes, and appends `?code=<uuid>` to the redirect URI. `POST /federation/saml/exchange` returns those credentials to anyone presenting the code — no `client_id`, no client secret, no PKCE verifier — and the identity SPA never calls it, so SAML users never get a hosted SSO session, consent, requested scopes or audience binding.

## Evidence
`internal/oauth/service_broker.go:96-98`
```go
if idp != nil && idp.ProviderType == shared.IDPTypeSAML {
	return nil, apperror.NewOAuthInvalidRequest("this identity provider uses SAML; start it from the SAML sign-in endpoint, not idp_hint")
}
```
`internal/idp/service_saml.go:243-263` — `generateTokens` then `samlStore.SetSession(ctx, samlExchangeKeyPrefix+code, loginResp, 5*time.Minute)` and `redirectURI + sep + "code=" + code`.
`internal/idp/service_saml.go:294-305`
```go
func (s *federationService) ExchangeSAMLCode(ctx context.Context, code string) (*LoginResponseDTO, error) {
	...
	if err := s.samlStore.GetSession(ctx, key, &resp); err != nil { ... }
	_ = s.samlStore.DeleteSession(ctx, key)
	return &resp, nil
```
`internal/idp/handler_saml.go:76-99` — body is `{code}` only. Scopes are fixed to `shared.DefaultTokenScope` and `aud` to the client identifier inside `generateTokens` (`service_federation.go:1866-1875`).
`grep` of `web/identity/src` finds no call to `/federation/saml/*` (only the console builds the metadata URL).

## Impact / failure scenario
- The `code` in the redirect query string is a bearer for a complete credential set: anyone who obtains it within 5 minutes (Referer to third-party assets on the landing page, logs, browser history, a malicious extension) gets the user's access/ID/refresh credentials, regardless of which client they are.
- SAML apps cannot use PKCE, consent, custom claim mappers, requested scopes/audiences, SSO session reuse, or `prompt`/`max_age` — feature and security parity with OIDC connections is lost (the owner expects Auth0/Cognito-style enterprise connections).
- Credentials sit unencrypted in Redis for 5 minutes.

## Root cause
SAML was implemented as a standalone SP that issues credentials itself rather than as an upstream leg of the OAuth broker.

## Recommended fix
1. Broker SAML like OIDC: allow `idp_hint=<saml>` in `StartBroker`, persist the broker session (app redirect, state, PKCE challenge, nonce), carry the broker-session reference in the SAML RelayState, and at the ACS call the same `ResolveBrokerUser`-style resolver + `issueAuthorizationCode`. The app then redeems a standard OAuth code at `/oauth/token` with PKCE/client auth.
2. Until then: bind the exchange code to the `client_id` (and require the client's authentication or a PKCE verifier sent at initiate), redeem atomically (`GETDEL`), store only a reference rather than the minted credentials, and shorten the TTL to ≤60 s.

## Acceptance criteria
- [ ] `/authorize?idp_hint=<saml-idp>` completes a standard authorization-code + PKCE flow.
- [ ] No endpoint returns credentials for a code without client binding.
- [ ] Minted credentials are never stored in Redis in plaintext.

## Tests to add
- Broker test: SAML `idp_hint` → AuthnRequest redirect with RelayState bound to the broker session; ACS → authorization code for the app.
- `ExchangeSAMLCode` (if kept): wrong `client_id`/verifier → Unauthorized; concurrent redemption → exactly one success.

## Related
- OAU-006 (area 02) — the OIDC broker callback itself skips consent/PKCE/policy/audience; both should converge on one pipeline.
- IDP-027 (SAML single-use guards are non-atomic), IDP-014 (SAML `sub`), IDP-011 (endpoint outside tenant gates).
- Area 02 (OAuth flows) — broker.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendation 2, the interim, branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).**
- `GET /federation/saml/initiate` requires `code_challenge` + `code_challenge_method=S256`; the challenge rides in the signed RelayState. `tenant_id` is no longer read there.
- The ACS stores a reference (`samlExchangeGrant`: user, provider, client, challenge), not the minted credentials, under a 60 s code.
- `POST /federation/saml/exchange` takes `{code, client_id, code_verifier}`, redeems with `GETDEL` (single winner), refuses another client or a wrong verifier, re-checks the client's connection and the user's status, and only then calls `generateTokens`.
**Tests** (the API changed, so they fail to build against the old code): `TestFederationService_ExchangeSAMLCode` (right client and verifier once, another client, wrong verifier, missing fields, 20 concurrent redemptions yield one).
**Left open.** Recommendation 1: allow `idp_hint=<saml>` in `StartBroker` and finish SAML at the ACS with an OAuth authorization code, so SAML apps get consent, scopes, audience and SSO like OIDC connections.

## Fix 2026-11-28 (sweep 4)
- Not changed: brokering SAML through `StartBroker` and finishing at the ACS with an OAuth code is a feature of its own. Note that with OAU-006 the OIDC broker gained the MFA step; the SAML path still refuses MFA-enforced tenants.

## Fix 2026-12-03
- **SAML through `/authorize` (Keycloak's SAML identity brokering).** `StartBroker` no longer refuses a SAML connection. It creates the same broker session (state, audience, PKCE of the app, browser binding) and redirects to the IdP with an AuthnRequest from the new `BrokerSAMLRequestURL` (`internal/idp/service_saml.go`; reached through `oauth.BrokerProviderResolver`). The RelayState is HMAC-signed with purpose `broker` and carries the broker session's state.
- ACS: `HandleSAMLResponse` now runs the same validation for both purposes (`validateSAMLResponse`: signature, AudienceRestriction, InResponseTo, single-use RelayState, NameID; `samlIdentityMetadata`: attribute mapping and email-domain verification). For `broker`, it stores only the verified identity (NameID, attributes, SessionIndex) under a single-use 60 s code and 302s to the OAuth broker callback `/api/v1/oauth/callback/{idp}?code=…&state=…`.
- The callback runs unchanged: `ResolveBrokerUser` takes the upstream identity from `brokerUpstreamIdentity` (OIDC code exchange or the SAML hand-off, single use, bound to the provider). Account linking (now browser-bound, IDP-003), JIT, the tenant's MFA step (OAU-006, so MFA-enforced tenants can use SAML), consent, audience and a standard authorization code follow the OIDC path. The SAML SessionIndex is recorded as the session's `idp_session_id`, like an OIDC upstream `sid`.
- Preserved: the standalone `/federation/saml/initiate` + `/exchange` flow (rec. 2 interim) is unchanged. `docs/features/federation.md` describes both.
- Tests: `TestSAMLBroker_ACSHandsTheIdentityToTheBrokerCallback` (real signed Response → callback redirect with code and state, no user lookup at the ACS, identity redeemed once), `TestSAMLBroker_WrongProviderCannotRedeem`, `TestSAMLBroker_RequestURLCarriesTheBrokerState`, `TestOAuthAuthorizeService_StartBroker/a_SAML_connection_starts_an_AuthnRequest_bound_to_the_broker_session`.
- Not run end to end against a real SAML IdP (the e2e tier has no SAML IdP).
