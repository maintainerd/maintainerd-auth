# TOK-007: Token introspection is unusable by resource servers on every transport (HTTP needs a console user's session; gRPC always answers active=false)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code). To confirm at runtime: gRPC `OAuthIntrospectionService/Introspect` with a valid access token returns `active:false`. HTTP `POST /api/v1/oauth/introspect` with only m2m client credentials returns 401 `No valid authentication found`. |
| Mode | Both |
| Component | `internal/oauth/routes.go:230-236`, `handler_token.go:180-212`, `service_token.go:793-911` (**in-flight file**), `handler_introspect_grpc.go:18-22`, `authentication.go:20-23`, `handler_discovery.go:38-42`; `internal/server/router.go:60`, `grpc_permissions.go:126`, `grpc.go:223-224` |
| Standard | RFC 7662 §2.1–2.2 (the caller authenticates as a protected resource, not a user); RFC 8414 (`introspection_endpoint`); RFC 9449 §6.2 (`cnf` in introspection) |

## Summary
Access-token revocation (logout, `/revoke`, reuse detection) lives in a server-side JTI denylist. A third-party resource server can therefore only see revocation through introspection, and introspection does not work for one. Over HTTP it is mounted on the VPN-only control plane behind `RequireManagementClient` + `JWTAuthMiddleware` + `UserContextMiddleware`. The caller needs a **human user's console token** in `Authorization` and must also post client credentials in the body. Over gRPC the handler passes empty client credentials, so client authentication always fails and every token is reported inactive. Semantics are also off: ID tokens are reported active, and DPoP-bound tokens are reported as `Bearer` without `cnf`.

## Evidence
1. HTTP route guards: `router.go:60` (`RequireManagementClient` on all internal `/api/v1`), then `oauth/routes.go:230-236`:
   ```go
   r.Route("/oauth", func(r chi.Router) {
       r.Use(middleware.JWTAuthMiddleware)
       r.Use(middleware.UserContextMiddleware(userService, appCache))
       ...
       r.Post("/introspect", tokenHandler.Introspect)
   ```
   A client_credentials token fails both: `management_client_middleware.go:64-66` (not the console client) and `user_middleware.go:111-113` ("User not found").
2. Because the header carries the user token, `client_secret_basic` is impossible. The handler reads only `client_id`/`client_secret` from the form (`handler_token.go:187-203`), so `private_key_jwt`/`client_secret_jwt` are impossible too. Discovery omits `introspection_endpoint` (`handler_discovery.go:38-42`).
3. gRPC always fails client authentication. `handler_introspect_grpc.go:19-25`:
   ```go
   result, oerr := h.svc.Introspect(ctx, OAuthIntrospectRequestDTO{...}, OAuthClientCredentials{})
   if oerr != nil {
       return &authv1.IntrospectResponse{Active: false}, nil
   }
   ```
   `authenticateOAuthClient` returns `invalid_client` for an empty `ClientID` (`authentication.go:21-22`). The handler test mocks the service (`handler_introspect_grpc_test.go:12-35`), so this was never caught. The gRPC listener is also off by default in standalone (`config.go:175-179`).
4. Semantics: `service_token.go:803` uses `ValidateTokenWithContext`, which accepts ID tokens and JWT refresh tokens. It then reports `Active: true, TokenType: "Bearer"` (`:816-818`) with no `cnf` for DPoP-bound tokens.
5. Consumer mismatch: `maintainerd-sdk/auth/introspect.go` expects `Provider.IntrospectionEndpoint` from discovery plus HTTP Basic client auth. Neither exists.

## Impact / failure scenario
- A billing API on another domain validates maintainerd tokens via JWKS. A user logs out or an admin revokes a token, and the RS keeps honouring it until `exp`, with no supported way to check.
- A peer service that uses gRPC introspection rejects **every** token.

## Root cause
Introspection was placed on the operator plane as an admin tool. The gRPC adapter was never given a way to identify the calling client after `callerMayIntrospect` started requiring one.

## Recommended fix
1. Mount `POST /api/v1/oauth/introspect` on the **public** plane, authenticated **only** by client authentication. Reuse the `/token` extractor so Basic, Post, `private_key_jwt` and `client_secret_jwt` all work. It must not sit behind `JWTAuthMiddleware`, `UserContextMiddleware` or `RequireManagementClient`. Allow only confidential/m2m callers.
2. Scope visibility by audience. A caller may introspect its own tokens, or tokens whose `aud` is an API linked to the caller in `client_apis`. That is tighter than today's "any client in my tenant".
3. Advertise `introspection_endpoint` and `introspection_endpoint_auth_methods_supported`, and rate-limit the endpoint.
4. gRPC: derive the caller client from the verified bearer (`grpcVerifiedCaller` → `client_id`) and pass it to a new `IntrospectForClient(ctx, req, caller *Client)`.
5. Use `ValidateAccessTokenWithContext` for the JWT branch, or report the real token type. Return `token_type: "DPoP"` plus `cnf.jkt` for bound tokens, and include `tenant_id` and `permissions`.

## Acceptance criteria
- [ ] An m2m resource-server client can introspect a token addressed to its API using only client authentication (all supported methods).
- [ ] A client cannot introspect tokens for APIs it is not linked to (it gets `active:false`).
- [ ] gRPC `Introspect` returns `active:true` for a valid in-scope token.
- [ ] ID tokens are never reported as active access tokens.
- [ ] Discovery advertises the endpoint.

## Tests to add
- Service tests with the real `authenticateOAuthClient` covering each auth method; scope-by-audience allow and deny.
- gRPC handler test without mocking the service (sqlmock or test DB): a valid token returns `active:true`.
- Router test: the public introspect route has no user-JWT requirement.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IAM-006](../05-iam-pdp-grpc-federation/IAM-006-grpc-introspect-always-inactive.md), [OAU-012](../02-oauth-oidc-flows/OAU-012-grpc-introspect-always-inactive.md), [OAU-025](../02-oauth-oidc-flows/OAU-025-introspection-unusable-by-resource-servers.md)
TOK-010 (PDP unreachable), TOK-008. See 05-iam-pdp-grpc (gRPC caller identity), 08-ecosystem-sdk (Go SDK introspect client).

## Fix 2026-11-28
- **HTTP:** `POST /api/v1/oauth/introspect` is now mounted on the public plane in `OAuthPublicRoute`, outside the JWT/user-context group, authenticated only by client authentication (Basic, `client_secret_post`, and now `client_assertion` — the handler passes `client_assertion_type`/`client_assertion` to `authenticateOAuthClient`). Public clients (`token_endpoint_auth_method=none`) are refused with `invalid_client`, since their client_id is public. Both discovery documents advertise `introspection_endpoint`.
- **gRPC:** the handler now introspects as the client of the bearer the interceptor verified (`JWTClaims.ClientID`) via the new `OAuthTokenService.IntrospectAsClient`; it used to pass empty credentials, so every token was inactive.
- **Semantics:** the JWT branch now only reports access tokens (`access_token`/`DPoP`) as active; ID tokens are inactive, JWT refresh tokens fall to the stored-row branch. A DPoP-bound token reports `token_type: "DPoP"`.
- Preserved: the tenant visibility rule (`callerMayIntrospect`), the refresh-token branch, and the control-plane mount (`OAuthInternalRouteWithRegistration`) — left in place for existing operator callers.
- Existing `TestOAuthTokenService_Introspect` cases now authenticate as a confidential caller (`introspectCallerRows`) — the old fixture was a public SPA.
- Tests: `TestOAuthTokenService_IntrospectAsClient`, `TestOAuthTokenService_Introspect_PublicClientRefused`, `TestOAuthIntrospectionGRPCHandler_UsesVerifiedCallerClient`, `TestOAuthRoutesMountEndpoints/POST_/oauth/introspect`, `TestOAuthDiscoveryHandler_AuthorizationServerMetadata_AdvertisesIntrospection`, `TestOAuthDiscoveryHandler_OIDCDocumentCompleteness`. All fail against the old code (overlay).
- Left open: audience-scoped visibility (caller sees tokens for its linked APIs only — today any client in the tenant), `cnf`/`tenant_id`/`permissions` in the response, `introspection_endpoint_auth_methods_supported`, a dedicated rate limit (only the public port's 100/min/IP global limit applies; a busy RS may exceed it). IAM-007 shares the root-cause class (service-facing routes under the router-wide `RequireManagementClient`) but needs IAM-005's audience gate; not changed here.

## Fix 2026-11-28 (sweep 4)
- Introspection responses for an active access token now carry `cnf` (DPoP `jkt`), `tenant_id` and `permissions` when the token has them. Both discovery documents advertise `introspection_endpoint_auth_methods_supported` (`client_secret_basic`, `client_secret_post`, `private_key_jwt`, `client_secret_jwt`; no `none`).
- Decision on visibility: kept tenant-wide (any confidential client of the token's tenant may introspect), which is Keycloak's default; per-API scoping would hide every default-audience token from resource servers.
- Left open: a dedicated, higher rate limit for introspection (only the public port's per-IP limit applies).
- Test: `TestOAuthTokenService_IntrospectAsClient/the_response_carries_cnf,_tenant_id_and_permissions` (fails on the old code).

## Fix 2026-12-03
- `POST /api/v1/oauth/introspect` (public plane) now sits behind the same limiter as `/token` (`OAuthTokenRateLimitMiddleware`), whose buckets are now keyed by endpoint (`rl:oauth_introspect:client:<id>` / `rl:oauth_introspect:fail:ip:<ip>`): 600 successful introspections per client per minute, 10 failed requests per IP per minute, its own budget separate from the client's token budget.
- `/api/v1/oauth/token` and `/api/v1/oauth/introspect` are exempt from the shared 100/min per-IP public ceiling (`ClientRateLimitMiddleware(..., exemptPaths...)`), since both have the dedicated per-client limiter. A busy resource server (or a backend exchanging codes, OAU-008's stated design) on one IP is no longer capped at 100/min.
- Preserved: token bucket keys (`rl:oauth_token:*`) unchanged; every other public path keeps the 100/min per-IP ceiling; 429s on protocol endpoints keep the OAuth error shape.
- Route golden: introspect gains `OAuthTokenRateLimitMiddleware` (no guard lost).
- Tests: `TestOAuthTokenRateLimit/introspection_has_its_own_per-client_bucket_(TOK-007)` (fails with a shared bucket — checked), `TestIPRateLimit_KeysByClientAndRoutePattern/paths_with_a_dedicated_limiter_skip_the_global_budget_(TOK-007)`.
