# OAU-008: The token endpoint shares the 10 req/min per-IP credential-stuffing limit, throttling device polling and server-side relying parties with a non-OAuth 429

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/server/router.go`, `internal/oauth/routes.go`, `internal/platform/middleware/rate_limit.go`, `internal/oauth/service_device.go` |
| Standard | RFC 8628 §3.4–3.5 (polling interval / slow_down), RFC 6749 §5.2 (error format), OIDC CIBA §7.3 |

## Summary
`POST /api/v1/oauth/token` is wrapped in `authRateLimit`, the same 10-requests-per-minute-per-IP bucket used for password login. Every grant type counts — authorization-code exchange, refresh, client_credentials, device and CIBA polling — keyed only by client IP. The device flow's own advertised polling interval (5 s → 12 requests/min) exceeds it, and any backend RP or NAT'd office exceeds it with more than 10 logins/refreshes per minute. The 429 body is the app envelope, not an OAuth error, so libraries abort instead of backing off.

## Evidence
`internal/server/router.go:232,297`:
```go
authRateLimit := securityMiddleware.IPRateLimitMiddleware(application.RedisClient, 10, time.Minute)
...
oauth.OAuthPublicRoute(api, ..., userProvider, application.Cache, authRateLimit, tenantRuntimeMiddleware...)
```
`internal/oauth/routes.go:130-136` applies that argument (`tokenRateLimit`) to `POST /token`. `internal/platform/middleware/rate_limit.go:77-99` keys on `rl:ip:<ip>:<path>` and answers `resp.Error(w, 429, "rate limit exceeded — try again later")`. `internal/oauth/service_device.go:29` — `devicePollInterval = 5` (12 polls/min). Global per-IP cap of 100/min on the whole public port also applies (`router.go:208`).

## Impact / failure scenario
- Device flow (x/oauth2 `DeviceAccessToken`, CLI tools): user takes > 50 s to approve → 11th poll gets `429 {"success":false,…}` → library returns a hard error (not `authorization_pending`/`slow_down`) → login fails.
- Next.js/Auth.js or Spring backend serving many users from one egress IP: the 11th code exchange or refresh within a minute fails → users bounced to error pages; refresh failures log users out.
- Corporate NAT: SPAs of many users share one IP for refresh.

## Root cause
A brute-force control designed for interactive credential endpoints was reused for a machine-to-machine protocol endpoint without per-client keys or grant awareness.

## Recommended fix
- Give `/oauth/token` its own limiter keyed by authenticated `client_id` (generous, configurable per tenant/client), plus a strict per-IP bucket that only counts **failed** client authentications / invalid grants (the brute-force signal).
- Exempt device/CIBA polling from the IP bucket; they are already paced by `interval`/`slow_down`.
- Return RFC-shaped errors on throttle: `{"error":"slow_down"}` for device/CIBA polls, otherwise `{"error":"temporarily_unavailable"}` (or 429 with OAuth JSON) plus `Retry-After`.

## Acceptance criteria
- [ ] A device client polling every 5 s for 15 minutes is never rate-limited.
- [ ] 100 successful code exchanges/min from one IP across different users succeed (subject to per-client config).
- [ ] Repeated invalid client secrets from one IP are still throttled.
- [ ] Throttle responses are OAuth-JSON with `Retry-After`.

## Tests to add
- Router test: 20 device polls in 60 s from one IP → no 429.
- Middleware test: failed-auth-only counting.

## Related
OAU-015 (non-OAuth error envelopes). Area 07 (rate limiting infrastructure).

## Fix 2026-11-28
- New `OAuthTokenRateLimitMiddleware` (`internal/platform/middleware/rate_limit_oauth_token.go`) replaces the 10/min login IP limit on `POST /oauth/token` (`internal/server/router.go`). Two buckets:
  - per client (`rl:oauth_token:client:<client_id>`, 600/min): counts only successful (2xx) responses, so it belongs to the authenticated client; a caller sending a victim's public client_id with bad credentials never charges it.
  - per IP (`rl:oauth_token:fail:ip:<ip>`, 10/min): counts only failed requests (any 4xx; for device/CIBA polls only 401, since `authorization_pending`/`slow_down` are normal 400s already paced by `interval`).
- Throttle answer is RFC 6749 JSON `{"error":"temporarily_unavailable"}`, 429, `Retry-After` = seconds left in the window, `Cache-Control: no-store`.
- Preserved: brute force of client secrets / grants from one IP is still cut at 10 failures/min; Redis nil/outage fails open like the other request limiters; the global 100/min/IP public-port limiter still applies to every path (so one IP tops out at 100 token calls/min).
- Not done: per-tenant/per-client configurable limits (fixed 600/min); `client_assertion` requests without a `client_id` form field have no client bucket (failure bucket still applies).
- Tests: `TestOAuthTokenRateLimit` (100 successes from one IP pass; 20 device polls pass; failures throttled with OAuth 429 + Retry-After, other IP unaffected; client bucket counts successes only). Fails with the old `IPRateLimitMiddleware(…,10,…)` swapped in (overlay).
