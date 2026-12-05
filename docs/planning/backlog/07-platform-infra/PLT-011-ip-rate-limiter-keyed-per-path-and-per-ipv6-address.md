# PLT-011: The "global 100 req/min per IP" limiter is keyed per (IP, URL path) and per full IPv6 address, so it does not bound a client's total request rate

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/rate_limit.go`, `internal/server/router.go` |
| Standard | OWASP ASVS V11.1.4; CWE-770 (allocation without limits) |

## Summary
`IPRateLimitMiddleware` builds its Redis key as `rl:ip:<ip>:<r.URL.Path>`. The router presents it as a global per-IP ceiling, but every distinct path gets its own 100/min (or 10/min for credentials) budget. Paths with identifiers (`/api/v1/tenant/{name}`, any 404 path) give unlimited budgets. IPv6 clients are keyed by their full /128, so one /64 gives 2^64 budgets. The middleware runs before routing, so random paths also make the attacker create one Redis key per request. Redis errors fail open on every tier, including the 10/min credential tier.

## Evidence
`internal/platform/middleware/rate_limit.go:77-83`:
```go
ip := extractClientIP(r)
key := fmt.Sprintf("rl:ip:%s:%s", ip, r.URL.Path)
count, ok := recordRateLimitHit(context.Background(), rdb, key, window)
if !ok {
    next.ServeHTTP(w, r)
    return
}
```
`internal/server/router.go:207-208`:
```go
// Global IP rate limit — 100 req/min per IP on the public port
r.Use(securityMiddleware.IPRateLimitMiddleware(application.RedisClient, 100, time.Minute))
```
`router.go:232`: `authRateLimit` uses the same middleware at 10/min. `rate_limit.go:196-211`: a Redis script error returns `(nil,false)`, which means allow, and the justification comment covers the tenant limiter only. `rate_limit_test.go:155` asserts the per-path key shape (`rl:ip:10.0.0.10:/api`).
`internal/tenant/routes.go:17`: public `GET /api/v1/tenant/{name}` (one key per name).

## Impact / failure scenario
- A single IPv4 client can exceed 100 req/min arbitrarily by spreading requests across endpoints or IDs (enumeration of tenant names, invite UUIDs, clients).
- A single IPv6 host rotating addresses inside its /64 bypasses every per-IP limit, including the 10/min login/register/reset ceiling. Combined with PLT-003/PLT-010 that means unmetered SMS or email sends.
- Redis memory grows with attacker-chosen path strings (each key lives 60 s and paths can be up to ~1 MB of headers).
- A Redis outage removes the credential-endpoint IP limit at the moment it matters.

## Root cause
The path was added to the key to give each endpoint its own budget, but this was not paired with a true per-client aggregate. IP normalisation does not account for IPv6 allocation sizes.

## Recommended fix
- Use two keys per request: `rl:ip:<prefix>` (true global per client) and `rl:ip:<prefix>:<route-pattern>`. Take the route pattern from chi (`chi.RouteContext(r.Context()).RoutePattern()`) after routing, or use a fixed group name, never the raw path.
- Normalise IPv6 to /64 (configurable) and IPv4 to /32.
- Fail closed (or fall back to a bounded in-process limiter) for the credential tier when Redis errors.
- Fix the router comment.

## Acceptance criteria
- [ ] 101 requests from one IP across 101 different paths within a minute yields 429 on the global tier.
- [ ] Requests from two addresses in the same IPv6 /64 share one budget.
- [ ] With Redis unavailable, credential endpoints do not run unmetered.
- [ ] Rate-limit keys are bounded by route patterns, not raw paths.

## Tests to add
- miniredis tests for path-spread, IPv6 /64 aggregation and the Redis-down behaviour of `authRateLimit`.

## Related
- PLT-005 (client IP derivation), PLT-003, PLT-010.

## Fix 2026-11-28 (second pass)
Commit `2fd57975`.
- New `ClientRateLimitMiddleware`: one budget per client across every path, keyed `rl:ip:<client>`. The public port's global tier (100/min) uses it. The raw path is no longer in any key, so 404/random paths neither escape the ceiling nor mint a Redis key each.
- `IPRateLimitMiddleware` (the per-route credential tier, `authRateLimit` 10/min) keys on `rl:ip:<client>:route:<chi pattern>` and never on the raw path. `/tenant/{name}` is one budget, not one per name.
- IPv6 clients are bucketed by /64 (`2001:db8:1:2::/64`); IPv4 stays per address.
- The router comment says what the tiers are.
- Tests: `TestIPRateLimit_KeysByClientAndRoutePattern` (spreading over 4 paths hits 429 on the global tier; three addresses in one /64 share a budget and another /64 does not; the per-route key is the pattern). It did not build on the old code. `TestIPRateLimitMiddleware_DifferentPathsSeparateKeys` became `…DifferentRoutesSeparateKeys`: the old test asserted the raw-path behaviour this ticket removes. The middleware and server packages pass.
Decision: the IP tiers still fail open when Redis errors. The comment in `recordRateLimitHits` explains the deliberate asymmetry: the credential surface's identifier limiter (`security.CheckRateLimit*`) already fails closed, so a Redis outage does not leave login unmetered. The /64 width is fixed (not configurable).
