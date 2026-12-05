# MTN-019: The only throttle on the shared management API is the tenant's own configurable limiter, keyed per raw path, so a tenant admin can switch it off or bypass it by varying UUIDs

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/rate_limit.go` (`TenantRequestRateLimitMiddleware`), `internal/server/router.go` (internal router), `internal/tenant/service_setting.go` (rate-limit config) |
| Standard | OWASP API4:2023 (unrestricted resource consumption), noisy-neighbour isolation in multi-tenant platforms |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
On the internal (management) router, the only request limiter is `TenantRequestRateLimitMiddleware`, driven by each tenant's own `rate_limit_config`. A tenant admin with `tenant-setting:update` can set `enabled: false` or add `exempt_ips` (step-up applies, TEN-008), and that tenant's load on the shared management API is then unthrottled. When enabled, the per-endpoint key includes the raw `r.URL.Path`, so every distinct resource UUID gets a fresh budget and a new Redis key. That is effectively per-resource, and Redis keys are unbounded.

## Evidence
- Internal router: `internal/server/router.go:36-41` builds `tenantRateLimit`. Every management route gets only that (`:83-133`). `mountCommonMiddleware` adds no IP limiter.
- `internal/platform/middleware/rate_limit.go:285-291`: `keys = append(keys, fmt.Sprintf("%s:path:%s", base, r.URL.Path))`.
- Tenant-controlled config: `tenant/routes.go:122-123` (`PUT /tenant-settings/rate-limit`), defaults `enabled:false` (`tenant/defaults_setting.go`).

## Impact
One tenant, maliciously or by a runaway script, can saturate the shared management API and database for every tenant, with nothing platform-owned to stop it. Path-keyed budgets also let a scraper walking user UUIDs avoid the per-endpoint limit.

## Root cause
The tenant setting doubles as the platform's protection. Keys use the concrete path instead of the route pattern.

## Recommended fix
1. Add a **platform-owned** per-tenant and per-principal ceiling on the internal router, configured by env and not tenant-editable. The tenant's own setting can only make its limits **stricter** below that ceiling.
2. Key per-endpoint budgets by the **route pattern** (`chi.RouteContext(r.Context()).RoutePattern()`), not `r.URL.Path`.
3. `exempt_ips` applies only to the tenant's own stricter limit, never to the platform ceiling.

Preserves: tenant-configurable limits for their own surfaces, the public-port limiters, and the token-endpoint limiter (OAU-008).

## Acceptance criteria
- [ ] With the tenant limiter disabled, a tenant's management traffic is still capped by the platform ceiling.
- [ ] Requests to `/users/{uuid}` with different UUIDs share one per-endpoint budget.

## Tests to add
- `rate_limit_test.go`: per-endpoint key equals the route pattern; the platform ceiling applies when the tenant config is disabled.

## Related
TEN-008, OAU-008, MTN-015.

## Fix 2026-12-03
Commit `5c1a09de`.
- New `ManagementTenantRateLimitMiddleware`: a platform ceiling per tenant and route pattern on every management route (internal router), from env `MANAGEMENT_TENANT_RATE_LIMIT_PER_MINUTE` (default 600, `0` disables). It runs before the tenant's own limiter, which can only be stricter; `exempt_ips` and `enabled:false` don't affect it. Fails open on a Redis error, like the tenant limiter.
- `TenantRequestRateLimitMiddleware` keys on the chi route pattern, not `r.URL.Path`. The middleware runs inside a subrouter, so the full pattern is looked up from the root router (`routePattern`). `endpoint_overrides` match the pattern first, then the literal path (old configs keep working).
- Tests (fail without the fix): `TestTenantRequestRateLimitMiddleware_KeysOnRoutePattern` (different UUIDs share one budget and one Redis key), `TestManagementTenantRateLimitMiddleware_CeilingTheTenantCannotLift` (tenant limiter disabled and caller IP exempt → still capped; per tenant; 0 disables).
- Docs: `docs/contributing/environment-variables.md`, `docs/features/multi-tenancy.md`. Not added: a per-principal ceiling (per tenant + route only).
