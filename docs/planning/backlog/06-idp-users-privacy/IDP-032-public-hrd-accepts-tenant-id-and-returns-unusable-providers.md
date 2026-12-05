# IDP-032: Public home-realm discovery accepts `tenant_id` (surface-contract violation, tenant enumeration) and returns inactive or client-unconnected providers

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/handler_federation.go` (`HomeRealmDiscovery`), `internal/idp/service_federation.go` (`HomeRealmDiscovery`, `HomeRealmDiscoveryByClient`) |
| Standard | Repo surface contract (CLAUDE.md: public 8081 handlers require `client_id`, reject `tenant_id`); OWASP ASVS V4.3 (enumeration) |

## Summary
`GET /federation/hrd` on the public port falls back to a numeric `tenant_id` when no `client_id` is given; the comment justifies this as an internal-surface fallback, but the route is mounted only on the public router. Anyone can iterate sequential tenant ids and, for each, learn whether the tenant exists, its default provider identifier/display name, and which email domains map to which enterprise IdPs. Independently, the matched provider is returned even if it is `inactive`, and `HomeRealmDiscoveryByClient` returns the tenant-level match even when that provider is not connected to the requesting client — the UI then routes the user into a login that the broker will refuse.

## Evidence
`internal/idp/handler_federation.go:94-134` — `tenant_id` accepted and parsed when `client_id` is absent ("tenant_id is accepted solely as an internal-surface fallback (this route is shared with the internal router)").
`internal/server/router.go:126-140` — "FederationPublicRoute is likewise absent" from the internal router; `:300` mounts it on the public router only.
`internal/idp/service_federation.go:953-971` — `FindByID(match.IdentityProviderID)` returned without `Status` check; default provider fallback likewise.
`internal/idp/service_federation.go:982-990` — client resolved with `FindByClientIDAndIdentityProvider(clientID, "")` (no connection join), then tenant-wide HRD.

## Impact / failure scenario
Tenant and enterprise-customer (domain→IdP) enumeration by unauthenticated callers; broken login routing after an IdP is deactivated or not enabled for an app.

## Root cause
Shared handler written for two surfaces after the internal mount was removed; HRD predates per-client connections.

## Recommended fix
Remove the `tenant_id` branch from the public handler (require `client_id`). Filter matches to `status='active'` providers that have an enabled `client_identity_providers` row for the resolved client; fall back to the client's default connection. Return the same response shape for unknown tenants/clients.

## Acceptance criteria
- [ ] `GET /federation/hrd?tenant_id=…` is rejected on the public port.
- [ ] HRD never returns an inactive provider or one not enabled for the client.

## Tests to add
- `handler_federation_test.go`: tenant_id-only request → 400.
- `service_federation_test.go`: inactive match → default; unconnected match → default.

## Related
- Area 04 (tenancy) — surface contract enforcement.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `e5fedadc`).** `GET /federation/hrd` requires `client_id`; `tenant_id` is no longer read (400 without `client_id`). `HomeRealmDiscovery(tenantID)` left the `FederationService` interface. HRD returns the domain's provider only when it is `active` and has an enabled connection to that client (`FindByClientIDAndIdentityProvider`), otherwise the tenant default.
**Tests:** `TestFederationService_HomeRealmDiscoveryByClient_OnlyUsableProviders` (fails without the filter), `TestFederationHandler_HomeRealmDiscovery/tenant_id_without_client_id_returns_400`.
