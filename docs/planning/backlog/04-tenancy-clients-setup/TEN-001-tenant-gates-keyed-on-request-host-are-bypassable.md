# TEN-001: Tenant IP allow-list, suspension and maintenance gates are keyed on the request host, so any caller not on the tenant's subdomain (and the whole token endpoint) bypasses them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/ip_restriction.go`, `tenant_status.go`, `maintenance.go`, `request_tenant.go`; `internal/server/router.go`; `internal/oauth/routes.go`; `internal/authn/service_client.go` |
| Standard | OWASP ASVS 5.0 V1.4 / V4.1.3 (access control enforced at a trusted, consistent point); V2.2 |

## Summary
A tenant's "authenticate only from these IPs" rules, its suspended/inactive status and its maintenance window are enforced by middleware that works out which tenant to check from the request **host** (Origin / X-Forwarded-Host / Host). The tenant that is actually authenticated comes from the `client_id`. A request that does not arrive on the tenant's hosted subdomain — a script calling the public API host directly, or any external app on its own domain — matches no tenant host, so every gate lets it through, and the login still runs for the `client_id`'s tenant. `/oauth/token` (refresh, client_credentials, code exchange, device, CIBA, token-exchange), `/oauth/par`, `/oauth/device_authorization` and `/oauth/ciba` carry no tenant gate at all.

## Evidence
`internal/platform/middleware/ip_restriction.go:88-93` — the IP gate picks its tenant from the host; no tenant host means no check:
```go
rt := ResolveRequestTenantTrusted(r)
if !rt.OK {
	// No tenant subdomain on the request → nothing to scope rules to.
	next.ServeHTTP(w, r)
	return
}
```
The same shape is in `tenant_status.go:42-46` and `maintenance.go:83-89`. The pass-through is pinned by `ip_restriction_authendpoint_test.go:64` ("unrecognized host: nothing to enforce, allowed through").

`internal/authn/handler_login.go:327-332` — public login never passes a tenant on, so `resolvePublicClient` takes the legacy branch at `internal/authn/service_client.go:121-131`, where "client_id alone determines the tenant".

`internal/oauth/routes.go:132-153` — the token, PAR, device and CIBA endpoints only get the per-IP `tokenRateLimit`; `tenantRuntimeMiddleware` is applied only to the `/authorize` and JWT groups (`routes.go:75`, `:85`). `findActiveClientByIdentifier` (`internal/oauth/service_token.go:1133-1147`) checks `clients.status` only and never looks at the tenant's status.

Causal chain:
1. Tenant X sets an IP allow-list (or is suspended, or enters maintenance).
2. The attacker reads X's public `client_id` from `GET /api/v1/tenant?domain=x.identity…` (public bootstrap).
3. `POST https://<public-api-host>/api/v1/login?client_id=<X client>` with no Origin header. Host = API host, so `ResolveTenantHost` fails and every gate passes.
4. The login authenticates against tenant X and returns tokens. `/oauth/token` keeps refreshing them from any IP, whatever X's status.

The comment at `ip_restriction.go:76-78` says "legitimate tenant logins always arrive on the tenant subdomain". That holds for honest browsers on hosted pages. It does not hold for an attacker, or for the owner's target case of an app on its own domain.

## Impact / failure scenario
- An attacker with stolen credentials bypasses the tenant's IP allow-list. That allow-list is the main reason it exists ("restricting WHERE users may authenticate from").
- A suspended or inactive tenant keeps issuing and refreshing tokens: client_credentials M2M, refresh-token rotation, and logins by any app not on the hosted subdomain. Suspension does not stop the tenant.
- A maintenance window does not freeze writes on the token or login paths, which is what it promises ("during a DB migration the login writes themselves … are exactly what the window means to freeze").
- On deployments where the API is not behind a trusted proxy, `ResolveRequestTenantTrusted` ignores Origin. The gates then never fire, even for honest hosted-login traffic.
- The system tenant is never gated. On the bare host the slug is `""`, and `tenantSlugResolverAdapter.ResolveTenantIDBySlug`/`ResolveTenantStatusBySlug` return `ok=false` for an empty slug (`internal/server/router.go:367-397`). So system-tenant IP rules and maintenance windows are dead configuration.
- The IP gate fails open on a DB error while resolving the slug (`ip_restriction.go:95-100`, `err != nil || !ok → next`), which contradicts its documented fail-closed posture.

## Root cause
The request host is used as the source of truth for tenant policy, instead of the tenant the request authenticates against (the `client_id`'s tenant pre-auth, the token's tenant post-auth). The host was introduced as a binding check against cross-tenant `client_id` use. It was then reused as the policy key, and a missing host is treated as "no tenant".

## Recommended fix
1. Add one service-level gate, `tenantgate.Enforce(ctx, tenantID, clientIP, op)`, that checks status, maintenance and IP rules for the authenticated tenant. Call it in every credential and token-minting service after the client is resolved: login, register, magic link, SMS, MFA verify, password reset, recovery, federation, `/oauth/token` for all grants, PAR, device authorization, CIBA initiation, and token exchange.
2. Keep host resolution only as a consistency check: if the host names tenant A and the client belongs to B, reject. Never treat "no host" as "no policy".
3. Fail closed when the tenant's rules or status cannot be loaded, as the login surface already does.
4. Remove or reword the pass-through test once the service gate exists.

## Acceptance criteria
- [ ] Login/register/magic-link/SMS for a tenant with an IP allow-list is refused from a non-allowed IP whatever the Host/Origin headers say.
- [ ] `/oauth/token` with `grant_type=refresh_token` and `client_credentials` returns `invalid_client`/`access_denied` for a client whose tenant is suspended or inactive.
- [ ] A suspended tenant cannot start PAR, device authorization or CIBA.
- [ ] A maintenance window returns 503 on login and token endpoints for that tenant's clients, from any host.

## Tests to add
- Service-level tests for each credential service: a suspended tenant, an IP-restricted tenant, and a tenant in maintenance, each called with no host context.
- Router-level test: `POST /api/v1/login?client_id=<restricted tenant client>` with `Host: <api host>` and no Origin → 403.
- Token endpoint tests for each grant type against a suspended tenant.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [PLT-001](../07-platform-infra/PLT-001-pre-auth-ip-restriction-keyed-on-request-host-not-authenticated-tenant.md)
- TEN-003 (a suspended tenant's admins can reactivate it), TEN-010 (suspension does not revoke sessions).
- IDP-007 (federation endpoints mounted outside the gates). That ticket assumes the OAuth surface is gated, but `/oauth/token`, `/par`, `/device_authorization` and `/ciba` are not, and the gates that are mounted are host-keyed.
- Authn/MFA area: the same pattern on step-up/MFA verification routes.

## Fix 2026-11-28

**Root cause fixed in the shared gates, not per service.** The three pre-auth gates (`AuthEndpointIPRestrictionMiddleware`, `AuthEndpointMaintenanceMiddleware`, `AuthEndpointTenantStatusMiddleware`) no longer pick their tenant from the host. They share `gateTenants` (`internal/platform/middleware/request_tenant.go`), which returns **every tenant the request names**: the owner of each `client_id` it carries (HTTP Basic username, every query/form/multipart `client_id`, and a JSON body `client_id`, which is the backup-code recovery case), plus the trusted host tenant as before. Every one is gated, so whichever source a handler reads, its tenant is among them, and naming an extra client can only add policy. The result is memoised per request, so the three gates resolve once.

The recommended per-service `tenantgate.Enforce` was not used: it means editing authn, oauth and user services, which other fixers own right now. Every credential and token handler takes its client from one of the sources above (checked: login, register, forgot/reset password, magic link, SMS, recovery, token for all grants, token exchange, PAR, device, CIBA, authorize), so gating at the edge reaches the same tenant.

Changes:
- `internal/app/adapters_tenant_gate.go` (new): `tenantGateResolver`, one query per lookup (client → tenant id/status/console flag; slug → tenant). It keeps "not found" apart from a DB error. `tenant.GetByName` folds both into NotFound, which is why the IP gate used to fail open on a DB error. Wired through `app.App` → `server.Application.TenantGateResolver`.
- `internal/server/router.go`: the gates use that resolver; the old `tenantSlugResolverAdapter` is removed. The whole `/oauth` mount is now inside a group with the three gates, so `/oauth/token`, `/par`, `/device_authorization`, `/ciba` and `/authorize` are gated. `oauth/routes.go` was not edited.
- The IP gate now fails closed (503) when the tenant lookup itself fails.
- The system tenant is now gated through its clients. The bare host slug still resolves to nothing.

Behaviour kept: the console exemption. Status and maintenance never block the tenant's seeded console client (`is_system` + `auth-console`) or the console host, so operators can still sign in to lift a suspension or window. IP rules still apply to them. Host-keyed gating still applies on top. The post-auth fail-open IP gate is unchanged.

Side effects to know about:
- `/oauth/revoke`, `/oauth/end_session` and `/oauth/connections` carry a `client_id` too, so they are now refused for a suspended, in-maintenance or IP-blocked tenant.
- A refused token request returns the gates' JSON (`403 tenant_unavailable`, `503 maintenance_mode`, `403` IP), not an RFC 6749 `invalid_client` body.

Not covered: endpoints that carry no `client_id` (the login MFA second leg, which is bound to the first leg's client; federation callbacks; email verification). Gating authenticated routes on the token's tenant is TEN-010.

Tests:
- `internal/platform/middleware/tenant_gate_test.go`: `TestAuthEndpointIPRestriction_KeyedOnClientNotHost` (query, form, Basic, masking client, JSON body, unknown client, resolver error), `TestAuthEndpointTenantStatus_KeyedOnClientNotHost`, `TestAuthEndpointMaintenance_KeyedOnClientNotHost`, `TestGateTenants_ResolvedOncePerRequest`. Each fails against the pre-fix gates (overlay run). The pass-through test is renamed "no client and unrecognized host".
- `internal/server/tenant_gate_router_test.go`: `TestPublicRouterGatesSuspendedTenantClientFromAnyHost` covers login, register, recovery, token (refresh, client_credentials), PAR, device, CIBA and authorize. The token, PAR, device and CIBA cases fail without the `/oauth` gate group.
- `internal/app/adapters_tenant_gate_test.go`: `TestTenantGateResolver`.

No DB change.
