# IDP-029: Mode B token federation authorizes API calls with upstream **ID tokens**, requires `aud` = the upstream client id (making "allowed audiences" redundant), skips `azp`, and does JIT + a DB write on every request

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federated_principal.go`, `internal/idp/service_federation.go` (`validateOIDCToken`) |
| Standard | OIDC Core §2/§3.1.3.7 (ID token is for the client; `azp` when multiple audiences); RFC 9068 (JWT access tokens: `typ=at+jwt`, `aud` = resource server); RFC 9700 §4.10 (audience restriction) |

## Summary
The resolver validates the presented bearer through `go-oidc`'s ID-token verifier with `ClientID = provider_client_id`, then additionally requires an `aud` in `allowed_audiences`, and only rejects Cognito tokens whose `token_use != "id"`. In effect the only credential Mode B accepts is an ID token minted for the upstream app — a token intended to be consumed by that app, not presented to APIs — while real upstream access tokens (aud = an API identifier) are rejected. Because the go-oidc check already pins `aud` to the client id, `allowed_audiences` adds nothing useful (admins must add the client id there for anything to work). `azp` is not checked for multi-audience tokens. Each API request opens a DB transaction, runs JIT provisioning for unknown subjects and rewrites `user_identities.metadata`.

## Evidence
`internal/idp/service_federated_principal.go:47-63`
```go
claims, err := idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), rawToken)
...
if tokenUse, ok := claims["token_use"].(string); ok && tokenUse != "id" {
	return nil, apperror.NewUnauthorized("token_use must be 'id'")
}
if audAllowed != nil && !validateAudience(claims, audAllowed) { ... }
```
`internal/idp/service_federation.go:1344-1353` — `oidclib.Config{ClientID: clientID, …}` (go-oidc requires `aud` ∋ client id).
`service_federated_principal.go:76-100` — per-request transaction, `refreshMetadata` UPDATE, `provisionUser` JIT.
`docs/features/federation.md:74` documents "`token_use` must be `id`".

## Impact / failure scenario
- Encourages clients to send ID tokens to APIs (token confusion; ID tokens carry more PII and are not audience-restricted to the API).
- Resource-server use of real IdP access tokens (Auth0/Okta/Entra APIs) is impossible, contrary to the owner's expectation of accepting external IdP tokens like Auth0/Cognito.
- Write amplification and lock contention on `user_identities` under API load; JIT can be triggered by API traffic rather than an interactive login.

## Root cause
Mode B reused the login-time ID-token validator instead of a resource-server access-token validator.

## Recommended fix
1. Accept upstream **access tokens** for Mode B: verify signature via JWKS, `iss`, `exp/nbf`, and `aud` ∈ `allowed_audiences` (without forcing `aud` = client id); require `typ` `at+jwt` or provider-specific markers (`token_use=access`, Entra `ver`/`scp`), and reject ID tokens.
2. Check `azp` when present against allowed client ids.
3. Do not JIT or update metadata on the request path; resolve read-only and cache the principal by `(idp_id, sub)` for the token lifetime.

## Acceptance criteria
- [ ] Mode B accepts an upstream access token whose `aud` is an allowed audience and rejects ID tokens.
- [ ] No write occurs on a Mode B request for an existing identity.

## Tests to add
- `service_federated_principal_test.go`: access token with allowed `aud` → principal; ID token → rejected; `azp` mismatch → rejected; existing identity → no `refreshMetadata`.

## Related
- IDP-024 (issuer resolution), IDP-001 (identity matching).
- Area 01 (JWT/middleware chain) — `MultiIssuerAuthMiddleware`.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (recommendations 2 and 3 in part, branch `worktree-agent-a0cc963cf0d85887d`, commit `8f9bbc8d`).** `resolveFederatedPrincipal` refuses a token whose `azp` is neither the upstream client id nor an allowed audience. For an existing identity it no longer rewrites `user_identities.metadata` on every API request (interactive logins still refresh it).
**Test** (fails without the fix): `TestResolvePrincipal_RefusesForeignAZP`.
**Left open.** Recommendation 1 (a resource-server validator for upstream access tokens: `aud` ∈ allowed audiences without forcing `aud` = client id, `typ`/`token_use=access`, reject ID tokens), JIT on the API path, and a principal cache.

## Fix 2026-11-28 (sweep 4)
- Not changed: a resource-server validator for upstream access tokens (provider-specific formats; Google/GitHub access tokens are opaque) is a feature of its own.

## Fix 2026-12-03
- Not built. The ticket's design is not clear enough to implement safely: "accept upstream access tokens" depends on the provider. Google and GitHub access tokens are opaque (they can only be checked through userinfo/tokeninfo, a network call per request). Entra v1/v2, Okta, Auth0 and Cognito issue JWTs with different markers (`ver`/`scp`, `typ: at+jwt`, `token_use: access`, `aud` = API identifier). Keycloak's equivalent (token exchange of an external token) is an exchange, not a resource-server validator.
- Plan (one ticket each):
  1. Provider config `accepted_access_token` (`jwt` | `introspection` | off, default off) plus a list of accepted `aud` values, kept separate from `allowed_audiences`, which are the ID-token audiences today.
  2. JWT path: verify via the provider JWKS, `iss`, `exp`/`nbf`, `aud` ∈ the accepted list (not forced to the client id), and require an access-token marker (`typ: at+jwt`, `token_use=access`, or `scp`/`ver` for Entra). Reject anything with `nonce`/`at_hash` (an ID token).
  3. Opaque path: RFC 7662 introspection at the provider's `introspection_endpoint` (or userinfo for GitHub-like providers), with a cache keyed by the token hash until `exp`, capped at 5 min.
  4. Principal resolution read-only (no JIT, no metadata write) with a per-`(idp_id, sub)` cache. `resolveFederatedPrincipal` already skips metadata writes for existing identities.
  5. Tests per provider family using recorded tokens and a stub JWKS/introspection server.
- Already done earlier: the `azp` check and no metadata rewrite on the API path.

## Fix 2026-12-03
- **RFC 8693 upstream exchange (Keycloak's external-to-internal token exchange):** `POST /oauth/token` with `grant_type=…token-exchange`, `subject_issuer=<provider identifier>`, `subject_token`, `subject_token_type` = `access_token`/`jwt` (upstream access token) or `id_token`. The client authenticates with any token-endpoint method and needs the token-exchange grant. `oauth.exchangeUpstreamToken` hands it to `idp.FederationService.ExchangeUpstreamToken` (consumer interface `oauth.UpstreamTokenExchanger`, adapter in `internal/app/adapters_oauth_broker.go`, wired in `services.go`). The handler never routes a `subject_issuer` request to workload identity federation. `actor_token`, a refresh-token subject and other `requested_token_type`s are refused.
- **Validation (plan items 1-3):** new OIDC config key `access_token_audiences` (allow-listed and validated; kept apart from `allowed_audiences`, the ID-token audiences; empty refuses access tokens; no migration, it is in the `config` JSONB). A JWT access token is verified with the provider's JWKS, `iss` and `exp` (go-oidc, client-id check skipped), must carry an access-token marker (`typ: at+jwt`, `token_use=access`, `scp`, `scope`, or Keycloak's `typ: Bearer` claim) and no ID-token marker (`nonce`, `at_hash`), and its `aud` must be an accepted audience (not forced to the upstream client id). An opaque token is introspected (RFC 7662) at the provider's discovered `introspection_endpoint` with the provider's client credentials; `active`, `exp`, `iss` are checked and an `aud`-less answer is matched on `client_id`. The endpoint comes only from discovery (the client secret is sent there, as for `token_endpoint`).
- **Gates:** the shared `exchangeExternalToken` (ex-`ExchangeExternalToken` body) applies the provider's and the connection's `allow_token_exchange`, single use of the upstream token, JIT rules, MFA-enforced-tenant refusal, and access+ID tokens without refresh. The connection's secret check is skipped only on this path, because the token endpoint already authenticated the client (all methods, including `private_key_jwt`).
- Preserved: `/federation/token` is unchanged (ID tokens, own client auth).
- Errors: Forbidden → `unauthorized_client`, Unauthorized/Conflict → `invalid_grant`, NotFound/Validation → `invalid_request`, else `server_error`.
- Tests: `TestFederationService_ExchangeUpstreamToken` (RFC 9068 token accepted; Cognito/Okta markers; ID token refused three ways; unaccepted audience, no configured audiences, bad signature refused; provider and connection opt-ins; introspection active/client_id/inactive/wrong aud; bad token type). With the ID-token validator in place of the new one, the accept/opt-in/introspection cases fail (overlay). `TestOAuthTokenExchangeService_SubjectIssuer`, `TestOAuthTokenExchangeHandler_SubjectIssuer` (new API).
- Docs: `docs/features/federation.md` (path 1b, config key), `docs/openapi.yaml` (`subject_token`, `subject_token_type`, `subject_issuer` on `OAuthTokenRequest`). No route change.
- DB: none.
- Left open: plan item 4 (Mode B API-path acceptance of upstream access tokens with a read-only, cached principal; `resolveFederatedPrincipal` still accepts ID tokens only) and GitHub-style providers whose opaque tokens have no introspection (userinfo carries no audience, so they are refused rather than trusted). Console has no field for `access_token_audiences` (set it in the provider config JSON).

## Fix 2026-12-05
Closed as decided (owner decision D5). `docs/adr/0004-upstream-idp-tokens-via-token-exchange.md` records that auth's API never accepts an upstream IdP token as a bearer: every route authorizes an auth-issued access token through `JWTAuthMiddleware`, and RFC 8693 token exchange with `subject_issuer` (`internal/oauth/service_token_exchange.go`, `exchangeUpstreamToken`, already built) is the supported path; a resource server that wants to trust the upstream provider validates its tokens itself. The ADR is linked from `multi_issuer_middleware.go` (foreign-issuer path) and `exchangeUpstreamToken`, and `docs/features/federation.md` §4 carries the decision. Follow-up, not in this batch: retire the foreign-issuer resolution in `MultiIssuerAuthMiddleware` (it still resolves/JIT-provisions on the public router, though no route accepts the result).

**Tests:** none (documentation decision; `tests/arch` comment rule passes).

**DB:** none
