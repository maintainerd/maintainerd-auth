# ECO-002: One global issuer and discovery document for all tenants, so a non-system tenant's app fails with `invalid_request: unknown client_id` unless the developer hand-builds a tenant host

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | maintainerd-auth `internal/platform/jwt/issuer.go`, `internal/oauth/handler_discovery.go`, `internal/oauth/service_authorize.go`, `internal/shared/frontend.go`, `internal/platform/middleware/request_tenant.go` |
| Standard | OIDC Discovery 1.0 §4 (issuer ↔ discovery URL); RFC 8414 §3; OIDC Core §3.1.3.7 step 2 |

## Summary
Every tenant of a deployment shares one issuer (`APP_PUBLIC_HOSTNAME`), one discovery document, one JWKS, and one signing key. The hosted-login surface, however, is tenant-scoped by subdomain (`{tenant}.identity.<base>`), and `/authorize` hard-rejects a client that does not belong to the tenant of the request host. Discovery has no way to tell a relying party which host its tenant uses. A non-system tenant's client therefore cannot be integrated from metadata alone: on the advertised or system host it fails with `invalid_request` / "unknown client_id". Auth0 (`https://{tenant}.auth0.com/`), Cognito (`…/{userPoolId}`), and Keycloak (`…/realms/{realm}`) each give every tenant its own issuer and discovery document.

## Evidence
`maintainerd-auth/internal/platform/jwt/issuer.go:24-29`. There is one issuer for everything:
```go
func TokenIssuer(clientDomain string) string {
    if issuer := strings.TrimSpace(config.AppPublicHostname); issuer != "" {
        return issuer
    }
```
`maintainerd-auth/internal/oauth/handler_discovery.go:29`: `issuer := config.AppPublicHostname`. There is no tenant input anywhere.

`maintainerd-auth/internal/oauth/service_authorize.go:500-504` (`PrepareAuthorize`) and `:266-271` (`Authorize`):
```go
if requestTenantID, ok := resolveRequestTenantID(ctx); ok {
    if client.TenantID != requestTenantID {
        return apperror.NewOAuthInvalidRequest("unknown client_id")
```
`resolveRequestTenantID` (`service_authorize.go:74-101`) maps the bare identity host to the **system** tenant (`rt.IsSystem` → `ResolveSystemTenantID`). `shared.ResolveTenantHost` (`internal/shared/frontend.go:84-126`) only recognises `{slug}.{identity base}`.

`maintainerd-auth/internal/platform/jwt/jwt.go:1172-1175`. Auth's own validator acknowledges the shared key:
```
// ... all tenants share one
// signing key here, so an unmatched iss lets a token minted for tenant A be
// presented as tenant B's.
```
`maintainerd-dev/README.md` ("URL scheme" table) confirms regular tenants log in at `{tenant}.identity.auth.maintainerd.local` while the API hosts are "not tenant-scoped".

Causal chain: a developer registers an app in tenant `acme` → uses discovery (or the documented `https://identity.<base>` host) → the hosted SPA calls `/api/v1/oauth/authorize` on the bare host → `RequestTenantMiddleware` resolves the system tenant → `client.TenantID != system` → `invalid_request: unknown client_id`.

## Impact / failure scenario
- Every app in a non-system tenant breaks with the most generic error possible, unless the developer learns the undocumented rule "use `https://{tenant-slug}.identity.<base>/authorize`". Production also needs wildcard DNS and TLS for that subdomain (see `maintainerd-demo/README.md` §1).
- Resource servers cannot scope trust by issuer. A token minted for tenant B carries the same `iss` as tenant A's, so `aud` (and an optional `tenant_id` claim) is the only isolation. ECO-003 shows the SDKs make `aud` optional.
- Standard libraries cache discovery per issuer. A multi-tenant SaaS on top of maintainerd cannot configure one provider per tenant, because all tenants are the same issuer with different, unadvertised login hosts.

## Root cause
Multi-tenancy was added to the UI and request-binding layer (subdomain resolution) but not to the protocol identity layer (issuer, discovery, keys). The authorization server is still modelled as one issuer.

## Recommended fix
**Design change: a per-tenant issuer.** Trade-offs are listed below.
- Issuer = `https://{tenant}.identity-api.<base>` (subdomain) **or** `https://identity-api.<base>/t/{tenant}` (path, like Keycloak realms). Serve `/.well-known/openid-configuration` per tenant with tenant-specific `authorization_endpoint` (the tenant's hosted login, see ECO-001), token, and JWKS. Keep the system tenant at the bare issuer for backward compatibility.
- Stamp `iss` with the client's tenant issuer. Validate `iss` against the tenant of the client/token, not against a global allow-list.
- Optionally use per-tenant signing keys, so one tenant's key compromise or rotation does not affect others.
- Trade-offs: path-based issuers avoid wildcard TLS and DNS but complicate cookie scoping. Subdomain issuers align with the existing hosted-login hosts but need wildcard certs. Either way it is a breaking change for existing RPs, so a migration window that accepts both issuers is needed.
- **Minimum interim fix:** expose per-tenant discovery at `{tenant}.identity.<base>/.well-known/openid-configuration` that keeps today's global `issuer` but advertises the tenant's own `authorization_endpoint`. Also show the tenant's exact login URL in the console client page.

## Acceptance criteria
- [ ] A client in tenant `acme` can be integrated with `oidc-client-ts`/`go-oidc` configured only with a single tenant-specific authority URL.
- [ ] Tokens minted for tenant `acme` carry an `iss` that tenant `beta`'s resource servers reject by issuer check alone.
- [ ] The console client page displays the exact issuer/authority URL to configure.

## Tests to add
- Discovery test per tenant: `issuer`, `authorization_endpoint`, `jwks_uri` all tenant-scoped.
- Authorize test: a tenant client via tenant discovery succeeds; the system host still rejects it.
- Cross-tenant token rejection by `iss` in the SDK verifier tests.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [TOK-016](../01-tok-cross-domain/TOK-016-global-issuer-cannot-route-rp-to-tenant-login-host.md)
ECO-001, ECO-003, ECO-008 (no usable tenant claim in SDKs). Areas 01, 02, and 04 own the server-side redesign.

## Fix 2026-11-28
- Kept ONE issuer (`jwt.TokenIssuer`) and one discovery document. Instead, when `/oauth/authorize` arrives on a login host whose tenant differs from the client's tenant, and the `redirect_uri` is registered for that client, the authorize API answers the hosted login with `{redirect_uri: https://{client-tenant}.identity…/oauth/authorize?<same query>}`. The identity SPA already navigates to any `redirect_uri` it gets, so an RP that follows discovery to the system host lands on its tenant's login page. No frontend change was needed.
- `internal/oauth/service_authorize.go`: `wrongTenantHost(client, redirectURI)` builds the refusal; `error_uri` carries the client tenant's authorize page only when the redirect_uri is registered (no tenant leak for an unregistered redirect). Used by both `PrepareAuthorize` and `Authorize`.
- `internal/oauth/handler_authorize.go`: `writeAuthorizeError` turns that refusal into the redirect answer. `prompt=none` (silent iframe) and PAR `request_uri` (already consumed) keep the `invalid_request` error, which still carries `error_uri`.
- Tenant isolation preserved: the host-tenant binding still refuses; no code is issued across tenants. Unknown client and unregistered redirect_uri behave as before.
- Discovery comment updated (`handler_discovery.go`).
- Tests: `TestWrongTenantHost_PointsAtClientTenantLoginHost/*`, `TestOAuthAuthorizeHandler_WrongTenantHostRedirect/*` (`internal/oauth/tenant_login_host_test.go`). All failed before the fix.
- Left open: per-tenant issuer/discovery/JWKS (rejected: one issuer was decided), the console client page showing the tenant login URL, and the SDK `iss`-based tenant isolation criterion (needs per-tenant issuers).
- Also covers TOK-016 (duplicate).

## Fix 2026-11-28 (sweep)
- No auth-repo work left, or not changed this sweep: the open items are in maintainerd core, the SDK repos, maintainerd-dev or maintainerd-demo (ECO-005/006/007/009/010/012/019/023/025/027/031), the console tenant-login-URL display (ECO-002), the reference-topology page (ECO-022) and per-app-type guides (ECO-026).

## Fix 2026-12-03
- Docs (auth-docs clone `/tmp/claude-1000/-home-reyco-xreyc-maintainerd/1d626efa-83f8-441b-864d-bd85c2505d13/scratchpad/auth-docs`, branch `docs/eco-integration-guides`, commit 6c347b74): `docs/integration.md` §2 now describes the shipped behaviour: the system login host forwards a tenant client's authorize request to `{tenant}.identity.<base>` when the `redirect_uri` is registered; `prompt=none` and PAR still need the tenant host, so the SPA and native guides set it (`metadataSeed` in oidc-client-ts). The troubleshooting row names those two cases.
- Left open: the console client page showing the tenant login URL. It is maintainerd-auth code (`web/console`), outside this pass (auth docs only). Per-tenant issuers stay rejected.
- Tests: none (docs only).

## Fix 2026-12-03
- The console client page (Client Credentials card) shows the client's **Login URL**: `<tenant identity origin>/oauth/authorize?client_id=<identifier>`. The origin is the tenant bootstrap's `identity_url` (the same source the registration-flow link uses), with `VITE_AUTH_IDENTITY_BASE_URL` as the fallback. This is the tenant's own authorization endpoint, so a non-system tenant's app no longer depends on the global discovery value.
- Decision kept: one issuer and one discovery document (per-tenant issuer was rejected earlier). A request that reaches the wrong tenant host is redirected to the client tenant's login host (earlier fix), so both paths work.
- Test (TS, not run: npm not used here): `ClientCredentials > shows the tenant login URL for the client`.
