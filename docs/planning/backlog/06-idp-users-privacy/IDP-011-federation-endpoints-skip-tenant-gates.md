# IDP-011: Token-minting federation endpoints are mounted outside every pre-auth tenant gate (suspended tenant, maintenance window, IP allow-list) and the credential rate limit

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go` (`buildPublicRouter`), `internal/idp/routes.go` (`FederationPublicRoute`) |
| Standard | OWASP ASVS V2.2 (anti-automation on authentication), V1.4 (consistent access-control enforcement points) |

## Summary
`/login`, `/register`, password reset, magic link and SMS login are wrapped in the 10 req/min credential limiter plus the pre-auth tenant gates (IP restriction, maintenance, tenant status), and the OAuth surface gets `tenantRuntimeMiddleware`. The whole `/federation/*` subtree — which contains three endpoints that mint end-user access/ID/refresh tokens (`/federation/token`, `/federation/oauth2/callback`, `/federation/saml/acs` + `/federation/saml/exchange`) — is mounted bare, with only the global 100 req/min/IP limit. A suspended or in-maintenance tenant, or a tenant that restricts authentication to specific IP ranges, still gets tokens issued through federation, and the federation services themselves check none of these conditions.

## Evidence
`internal/server/router.go:244-251` — credential group:
```go
api.Group(func(rl chi.Router) {
	rl.Use(authRateLimit)
	rl.Use(authEndpointIPRestriction)
	rl.Use(authEndpointMaintenance)
	rl.Use(authEndpointTenantStatus)
	authn.RegisterPublicRoute(rl, h.register)
	authn.LoginPublicRoute(rl, h.login)
```
`internal/server/router.go:297-300` — OAuth gets the gates, federation does not:
```go
oauth.OAuthPublicRoute(api, …, authRateLimit, tenantRuntimeMiddleware...)
// Federation HRD (public, no cookie auth)
idp.FederationPublicRoute(api, h.federation)
```
`internal/idp/routes.go:11-47` — the subtree includes `POST /federation/token`, `POST /federation/oauth2/callback`, `POST /federation/saml/acs/{id}`, `POST /federation/saml/exchange`. The services (`ExchangeExternalToken`, `ExchangeOAuth2Code`, `HandleSAMLResponse`, `generateTokens`) check IdP and client status only — never tenant status, maintenance, or IP rules.

## Impact / failure scenario
- Tenant suspension (billing, abuse, incident response) and maintenance windows do not stop federated sign-in: end users of a suspended tenant keep minting tokens via `/federation/token` or SAML from the tenant's own identity subdomain.
- A tenant's "authenticate only from these IPs" rule is bypassed by anyone holding an upstream credential.
- `/federation/token` and `/federation/oauth2/callback` get 10× the brute-force/automation budget of `/login` and drive outbound IdP calls (see IDP-030).

## Root cause
`FederationPublicRoute` was registered alongside HRD as "public, no cookie auth" rather than as a credential endpoint; the comment still describes it as HRD-only.

## Recommended fix
1. Split the router: mount `/federation/token`, `/federation/oauth2/callback`, `/federation/saml/initiate|acs|exchange|logout` inside the credential group (rate limit + IP restriction + maintenance + tenant status). Keep only HRD and SAML metadata/SLO outside.
2. Because those gates are Origin/Host-derived, also enforce tenant status + maintenance in the federation services using `idp.TenantID` (authoritative, not spoofable), e.g. a shared `assertTenantAcceptsLogins(tenantID)` used by `generateTokens` and `createBrokerSession`.
3. Apply the tenant's IP-restriction rules by `idp.TenantID` inside the service for token-minting calls.

## Acceptance criteria
- [ ] With the tenant `suspended` or in maintenance, every federation token-minting endpoint returns the same `tenant_unavailable` error as `/login`.
- [ ] A tenant IP allow-list blocks federation token minting from other IPs.
- [ ] Federation token endpoints are limited at the credential rate.

## Tests to add
- `internal/server/routes_test.go` (or router test): assert the federation token routes carry the credential middleware chain.
- Service tests: `ExchangeExternalToken`/`HandleSAMLResponse` with a suspended tenant → refused.

## Related
- TEN-001 (area 04) / PLT-001 (area 07) — the same gates are keyed on the request host and are bypassable even where mounted; fixing those in the service layer by authenticated tenant should include the federation services.
- Area 03 (authn) — the same Origin-derived gates on `/login`; Area 07 (platform) — rate-limit middleware.
- IDP-006 (user status), IDP-030 (outbound discovery amplification).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** `idp.FederationPublicRoute` takes the credential chain and wraps every route that mints or hands out end-user tokens: `POST /federation/token`, `GET /federation/saml/initiate`, `POST /federation/saml/acs/{id}`, `POST /federation/saml/exchange`. `buildPublicRouter` passes `authRateLimit` (10/min/IP), `authEndpointIPRestriction`, `authEndpointMaintenance` and `authEndpointTenantStatus`, the same chain as `/login`. HRD, SP metadata and both SLO endpoints stay outside: they mint nothing, and logout must keep working for a suspended tenant.
**Why no separate service-level check (recommendation 2).** The gates already key on the client_id (TEN-001), not the host. `/federation/token` and `saml/initiate` carry it, and after IDP-017 the SAML exchange requires it too and the ACS no longer mints anything. The client must be connected to the provider, so its tenant is the provider's tenant.
**Tests** (fail without the fix): `TestPublicRouterGatesSuspendedTenantClientFromAnyHost` (federation token, SAML initiate and exchange cases) and `TestPublicRouterCredentialRoutesCarryTheStrictIPLimit` (federation token, ACS, exchange).
