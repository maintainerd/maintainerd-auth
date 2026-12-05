# IDP-015: `/federation/token` converts any upstream ID token for a connected IdP into a full maintainerd session (incl. refresh) with no opt-in, no replay control and no per-client permission

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`ExchangeExternalToken`), `internal/idp/handler_federation.go`, `internal/idp/routes.go` |
| Standard | RFC 8693 (token exchange: client authentication + policy on `subject_token_type`); RFC 9700 §2.2/§4.x (sender-constraining, replay); OIDC Core §3.1.3.7 (`nonce` binds an ID token to the requesting session) |

## Summary
Every active IdP that is connected to any client automatically exposes an unauthenticated public endpoint that accepts a bare upstream ID token and returns maintainerd access, ID **and refresh** credentials plus a server session. There is no provider- or client-level switch (the existing `allow_token_federation` flag only governs Mode B), no client authentication, no `nonce` binding, and no `jti`/one-time-use check, so a captured ID token can be exchanged repeatedly until it expires, and a short-lived upstream authentication artefact is upgraded into long-lived maintainerd refresh credentials. Comparable products ship this capability off by default (Keycloak external→internal token exchange is a preview feature requiring explicit per-client permission; Auth0's native social token exchange is configured per connection).

## Evidence
`internal/idp/routes.go:13-14` — `r.Post("/token", h.ExchangeExternalToken)` on the public, unauthenticated subtree.
`internal/idp/service_federation.go:334-349`
```go
idp, err := s.idpRepo.FindByIdentifier(req.ProviderIdentifier)
...
if idp.Status != "active" { ... }
...
claims, err := idpValidateOIDCToken(s, ctx, idp.IssuerOrEmpty(), idp.ProviderClientIDOrEmpty(), req.ExternalToken)
```
— no check of `idp.AllowTokenFederation`, no `nonce`, no `jti` store, no client secret/assertion for `req.ClientID` (public `client_id` string only, `:381`).
`internal/idp/service_federation.go:1899` — a refresh credential is minted for every exchange.
`docs/features/federation.md:33-43` documents this path; `:159` documents `allow_token_federation` as Mode-B-only.

## Impact / failure scenario
- Enabling "Sign in with X" for browser login silently also enables an API that turns *any* X-issued ID token with our `aud` (e.g. one obtained via implicit/hybrid flow, from an SPA sharing the client id, from logs or an XSS on another app) into a persistent maintainerd session.
- Replays within the ID token lifetime create unlimited sessions/refresh credentials for the token's subject.
- It is the vehicle for IDP-001 and IDP-004-style attacks without any browser interaction.

## Root cause
The endpoint was designed for a first-party SPA that already holds an upstream ID token, but was exposed for every provider and client without an authorization model.

## Recommended fix
1. Gate it behind an explicit per-provider flag (`allow_token_exchange`, default false) and a per-client permission ("this client may exchange tokens from IdP X"); refuse otherwise.
2. Require client authentication for confidential clients; for public clients require DPoP or PKCE-like binding, and only accept ID tokens whose `nonce` was issued by maintainerd (expose a nonce endpoint) — or accept only upstream **access** tokens validated via introspection/userinfo.
3. Record `jti` (or a hash of the token) in a replay cache until `exp`; reject reuse.
4. Do not issue a refresh credential from this endpoint by default (configurable).
5. Consider re-implementing it as RFC 8693 at `/oauth/token` (`subject_token_type=urn:ietf:params:oauth:token-type:id_token`) so it shares client auth, consent, scopes and audit with the OAuth server.

## Acceptance criteria
- [ ] `/federation/token` returns 403 for a provider/client pair not explicitly enabled.
- [ ] The same upstream ID token cannot be exchanged twice.
- [ ] Refresh credentials are not issued unless configured.

## Tests to add
- `service_federation_test.go`: provider without the flag → Forbidden; replayed token (same `jti`/hash) → Unauthorized; no refresh credential by default.
- Handler test for client authentication requirement.

## Related
- IDP-001, IDP-004 (exploitation vehicle), IDP-011 (endpoint outside gates), IDP-016 (sibling OAuth2 callback endpoint).
- Area 02 (OAuth flows) — RFC 8693 implementation at `/oauth/token`.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).**
- New provider flag `allow_token_exchange` (migration 016 in place, model, create/update DTOs, service, response DTO, console switch "Allow token exchange"; default off). `ExchangeExternalToken` returns 403 when it is off.
- The upstream ID token is single-use: `consumeExternalToken` records its SHA-256 with `SET NX` until the token's `exp` (minimum 1 min), and a second exchange returns 401.
- The route is behind the credential chain (IDP-011).
**Tests** (fail without the fix): `TestFederationService_ExchangeExternalToken_OptInAndReplay`.
**Left open.**
- A per-client permission and client authentication or DPoP/nonce binding (recommendations 1 second half and 2).
- No refresh credential by default (acceptance 3). That is a mint-time change, so it is left to ARC-022: `generateTokens` in `internal/idp/service_federation.go` always mints a refresh token; it needs an `issueRefresh bool` (false from `ExchangeExternalToken`).
- gRPC `CreateIdentityProviderRequest`/`Update…` have no `allow_token_exchange` field yet (proto change); a gRPC update leaves it false, which fails closed.

## Fix 2026-11-28 (after the ARC-022 rebase, commit `f2cb2a0c`)
**Changed.** `federationService.generateTokens` takes `issueRefresh bool`. `ExchangeExternalToken` passes false, so `/federation/token` returns access and ID tokens only; the SAML exchange passes true. Acceptance 3 is met. `docs/features/federation.md` says so.
**Test** (fails without the fix): `TestFederationService_ExchangeExternalToken_Branches/success_with_JIT_provisioned_user` asserts an empty `refresh_token`.
**Still open.** A per-client permission ("this client may exchange tokens from IdP X"), client authentication or DPoP/nonce binding for the caller, and the `allow_token_exchange` field on the gRPC IdP messages.

## Fix 2026-11-28 (sweep 4)
- Not changed: a per-client "may exchange tokens from IdP X" permission needs a schema change on the client↔provider connection and console UI; the gRPC field needs a proto change.

## Fix 2026-12-03
- **Per-client permission:** new column `client_identity_providers.allow_token_exchange BOOLEAN NOT NULL DEFAULT FALSE`. This is the client↔provider connection, Keycloak's per-client token-exchange permission. `/federation/token` now needs the provider flag (earlier fix) and this connection flag. Otherwise it answers 403 "this client may not exchange tokens from this identity provider". New `idp.ClientRepository.FindTokenExchangeGrant` (adapter in `internal/app/adapters_idp.go`), checked in `ExchangeExternalToken`'s client resolution before any JIT write or minting.
- **Caller authentication:** a confidential client must present its secret, as `client_secret` in the body or with HTTP Basic (`TokenExchangeGrant.authenticates`; the previous secret is accepted during its rotation grace). A key-only client (`private_key_jwt`) cannot use this endpoint. Public clients (`none`) rely on the explicit grant plus the existing single-use upstream token.
- Management: `PUT /clients/{client_uuid}/identity_providers/{id}` accepts `allow_token_exchange` (omitted = unchanged; `ClientService.UpdateConnection` gains a `*bool`), and connection responses report it. Console: "Allow token exchange" switch on a non-system connection (TS not compiled). OpenAPI descriptions updated.
- DB: `ALTER TABLE client_identity_providers ADD COLUMN allow_token_exchange BOOLEAN NOT NULL DEFAULT FALSE;`. **Behaviour change:** an existing integration that uses `/federation/token` must have the switch turned on for its client.
- Tests: `TestFederationService_ExchangeExternalToken_PerClientGrant/*` (connection without the permission → 403, unconnected → 403, confidential without/with wrong secret → 401, right secret and permitted public client accepted, previous-secret grace). Client tests updated for the new column.
- Left open: the gRPC `CreateIdentityProviderRequest`/`Update…` still have no `allow_token_exchange` (the proto and generated code must be regenerated; a gRPC update leaves the provider flag false, which fails closed).

## Fix 2026-12-03
- **gRPC:** `allow_token_exchange` added to `IdentityProvider` (19), `CreateIdentityProviderRequest` (15), `UpdateIdentityProviderRequest` (16) and `ClientIdentityProvider` (12) in `proto/maintainerd/auth/v1/`. Generated with the repo's `make proto` (`buf generate`, `proto/buf.gen.yaml`). Only `client.pb.go` and `identity_provider.pb.go` are kept: the local generators are a patch/minor newer (protoc-gen-go v1.36.12, protoc-gen-go-grpc 1.6.2), and the other files changed only in their version header or grpc boilerplate.
- `client.toClientProto` fills `ClientIdentityProvider.allow_token_exchange` from the default connection (the gRPC `Client.identity_provider` is that connection's provider). The IdP messages are wire shape only: no IdP gRPC service is registered (REST is the control plane; see the proto header comment), so nothing maps them yet.
- Not added: a gRPC RPC to change a connection's permission (REST `PUT /clients/{client_uuid}/identity_providers/{id}` does it). The gRPC `ClientService` has no connection RPCs at all.
- Test (fails without the fix): `TestClientHelpersFull/toClientProto_reports_the_default_connection's_token-exchange_permission`.
- DB: none.
