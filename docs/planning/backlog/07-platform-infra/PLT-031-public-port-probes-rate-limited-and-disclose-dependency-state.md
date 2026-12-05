# PLT-031: Public-port health probes run behind the IP rate limiter, and `/ready` tells the internet the DB/Redis state and exact version

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go`, `internal/server/health.go` |
| Standard | OWASP ASVS 14.3.3 (do not expose version / component detail); Kubernetes probe guidance (probes must not be throttled) |
| Found | Re-audit 2026-11-28 |

## Summary
On the public router the probe routes are registered after `r.Use(IPRateLimitMiddleware(…100…))` and the multi-issuer middleware. In chi, `Use` applies to every route on that mux, so the probes are rate-limited and pass through federation token parsing, although the comment above them says "no auth, no rate-limit". The public `/ready` and `/readyz` also return which dependency is down and `config.AppVersion` to anyone.

## Evidence
`internal/server/router.go:205-216`: `mountCommonMiddleware(r)`, then `r.Use(securityMiddleware.IPRateLimitMiddleware(application.RedisClient, 100, time.Minute))`, then `r.Use(multiIssuerMW)`.
`router.go:218-223`: `// Health / readiness probes (no auth, no rate-limit)` followed by `/health`, `/healthz`, `/ready`, `/readyz`, `/livez`.
`internal/server/health.go:39-80`: `handleReady` returns `{"status":…,"version":config.AppVersion,"dependency":{"database":"unreachable","redis":…,"jwks":…}}`.
A private management port with the same probes already exists (`router.go:146-159`, `internal/server/rest.go:72-76`), and the release image's `HEALTHCHECK` deliberately probes `:8081/readyz` too (`Dockerfile`, HEALTHCHECK).

## Impact / failure scenario
- A load balancer or probe source that shares one egress IP gets 429 after 100 checks per minute per path, and the instance is marked unhealthy while it is fine.
- An outsider can watch the public `/readyz` to learn when the database or Redis is down and which exact version is deployed.

## Root cause
Probes were added to the public router after its global middleware, so they inherit it; the readiness body was designed for internal probes and reused unchanged on the public port.

## Recommended fix
Keeps every probe path on every port (the Dockerfile `HEALTHCHECK` and any LB config keep working) and keeps the full detail on internal and management ports:
- On the public router, register the probe routes in a group that is mounted before the IP limiter and the multi-issuer middleware (or wrap only the `/api/v1` and discovery routes with them).
- On the public port, answer readiness with status only (`{"status":"ready"}` / 503 `{"status":"not ready"}`), without `dependency` and `version`. Internal (8080) and management (8082) keep the current body.
- Fix the comment.

## Acceptance criteria
- [ ] 200 consecutive `GET /readyz` from one IP on the public port never return 429.
- [ ] Public `/readyz` body has no `version` and no `dependency` field; management `/readyz` still has both.

## Tests to add
- `router_test.go`: public `/readyz` is not rate-limited (nil-Redis does not prove it; use miniredis) and omits detail; management `/readyz` keeps detail.

## Related
- PLT-011 (IP limiter keyed per path), PLT-029 (readiness ignores gRPC).

## Fix 2026-11-28
- `buildPublicRouter` registers `/health`, `/healthz`, `/ready`, `/readyz`, `/livez` on the bare mux, then applies the 100 req/min IP limiter and the multi-issuer middleware with `r.With(...)` to every other route (OpenAPI, discovery, `/api/v1`). chi forbids `Use` after routes, hence `With`.
- `handleReady(application, detail bool)`: the public port passes `false` and returns only `{"status":"ready"|"not ready"}` (same 200/503). Public `/livez` returns `{"status":"ok"}` without the version. Internal (8080) and management (8082) keep the full body.
- Runbook probe table updated.
- Test: `TestPublicProbes_NotRateLimitedAndStatusOnly` (miniredis + sqlmock; 120 `/readyz` from one IP all 200, no detail; management keeps detail). Failed before at probe 101 with 429.
- Note: unmatched paths (404/405) on the public port are no longer counted by the global IP limiter, because they never reach a route wrapped by it.
