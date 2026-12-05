# PLT-005: Default trusted-proxy set covers all RFC1918/ULA space, and the right-to-left XFF walk skips private client IPs, so private-network clients can spoof their IP

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/security_middleware.go` (`initTrustedProxies`, `extractClientIP`), `docs/contributing/environment-variables.md` |
| Standard | OWASP ASVS V1.4 / V11.1.4; CWE-348 (Use of Less Trusted Source), CWE-290 |

## Summary
With `TRUSTED_PROXY_CIDRS` unset, the app trusts forwarded headers from **every** RFC1918 and ULA peer (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`). The env reference documents the default as "(unset)". In Kubernetes or VPC deployments, any pod or host on the private network can call the app directly with an arbitrary `X-Forwarded-For`. Separately, the walk "skip entries that are trusted proxies" also skips the **real client** when that client has a private IP (VPN users of the internal console, corporate LAN users of an on-prem deployment). The attacker-supplied left-most entry then becomes the client IP. `TRUST_ALL_PROXIES=true` has no production guard. It only logs a warning, and the dev sample sets it.

## Evidence
`security_middleware.go:190` and `:200-203`:
```go
const defaultTrustedProxyCIDRs = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
...
raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS"))
if raw == "" {
    raw = defaultTrustedProxyCIDRs
}
```
`security_middleware.go:270-281`:
```go
for i := len(parts) - 1; i >= 0; i-- {
    candidate := net.ParseIP(strings.TrimSpace(parts[i]))
    ...
    if isTrustedProxy(candidate) && !trustAllProxies {
        continue // another hop in our own infrastructure
    }
    return candidate.String()
}
```
Worked example: a VPN client `10.8.0.5` sends `X-Forwarded-For: 198.51.100.7`. nginx appends, giving `198.51.100.7, 10.8.0.5`. `10.8.0.5` is "trusted" and skipped, so the result is `198.51.100.7`.

`security_middleware.go:192-198`: `TRUST_ALL_PROXIES=true` only produces `slog.Warn`, with no `APP_ENV=production` refusal (contrast the DB SSL guard in `config/db.go:19`). `maintainerd-dev/.env-samples/maintainerd-auth.env:104` sets `TRUST_ALL_PROXIES=true` (commented as local-only).

Docs drift: `docs/contributing/environment-variables.md:43-44` lists both variables as "(unset)". `docs/operations/edge-and-security-hardening.md` §1b tells operators to set `TRUSTED_PROXY_CIDRS` but does not say that leaving it unset already trusts all private space.

## Impact / failure scenario
Every per-IP control keys on `extractClientIP`: the per-IP rate limits (`rate_limit.go:77`), tenant IP allow/deny rules (`ip_restriction.go:128`), threat/velocity detection, and the IP stored in `auth_events` / `management_audit_log`. Any workload or user inside the private network can:
- rotate XFF per request to evade rate limits and lockout velocity checks,
- claim an allow-listed IP to pass a tenant IP allowlist,
- forge the IP recorded in audit trails, including for internal console actions over VPN.

## Root cause
A convenience default sized for the docker-compose topology is used as the production default. The "skip trusted hops" algorithm assumes clients never share address space with proxies.

## Recommended fix
- Default `TRUSTED_PROXY_CIDRS` to loopback only, or to nothing when `APP_ENV=production`, and require operators to name their edge CIDRs. Log the effective trusted set at startup.
- Refuse `TRUST_ALL_PROXIES=true` when `APP_ENV=production` unless an explicit override is set.
- Prefer a hop-count model (`TRUSTED_PROXY_HOPS=N`: take the Nth entry from the right) or skip only the configured proxy addresses, not every private IP.
- Fix the env doc to state the real default.

## Acceptance criteria
- [ ] With no trust config in production, a direct private-network peer's XFF is ignored.
- [ ] A private-IP client behind a trusted proxy cannot shift its resolved IP by prepending XFF entries.
- [ ] Startup fails (or requires an explicit override) for `TRUST_ALL_PROXIES=true` in production.
- [ ] The env doc matches the code.

## Tests to add
- `client_ip_test.go`: "private client behind trusted proxy prepends spoofed XFF, expect the private client IP".
- Config test: production plus `TRUST_ALL_PROXIES=true` is rejected.

## Related
- PLT-001 (the trusted-peer decision also gates `Origin`/`X-Forwarded-Host` tenant resolution), PLT-011 (rate-limiter keying).
- 01-token-cross-domain / CORS owner, because `ResolveRequestTenantTrusted` shares this trust decision.

## Fix 2026-11-28 (second pass)
Commit `3fbe6bbd`.
- With `TRUSTED_PROXY_CIDRS` unset, production now trusts only loopback. Development keeps loopback + RFC1918/ULA for the nginx-in-docker compose. Production logs a WARN telling the operator to set the ingress CIDRs; both modes log the effective set at startup.
- `config.Init` fails when `APP_ENV=production` and `TRUST_ALL_PROXIES=true` (`checkTrustAllProxies`). The ticket offered "or an explicit override"; refusing is the simpler choice, and `TRUSTED_PROXY_CIDRS` covers the legitimate case.
- The env reference and edge guide now state the real defaults and the refusal.
- Tests: `TestExtractClientIP_ProductionDefaultTrustsLoopbackOnly` (production: a private peer `10.8.0.5` sending `X-Forwarded-For` stays `10.8.0.5`; development: the header is honoured) and `TestCheckTrustAllProxies`. The first failed on the old code; the second did not build. The middleware, config and server packages pass.
- Upgrade note: a production deployment behind an ingress that never set `TRUSTED_PROXY_CIDRS` now sees the ingress IP for every client until it sets them. The startup WARN says so.
Not done: the hop-count model (`TRUSTED_PROXY_HOPS`). With an explicitly configured CIDR that also contains clients (for example a VPN pool inside the proxy range), the right-to-left walk can still skip a private client; that case needs the hop count.

## Fix 2026-11-28 (sweep)
Commit `65f21475`. The hop-count model: `TRUSTED_PROXY_HOPS=N` (positive integer; invalid values are logged and ignored). When the peer is a trusted proxy and N is set, the client IP is the `X-Forwarded-For` entry N places from the right (repeated headers are joined into one list), the address the outermost of our N proxies saw. A shorter chain yields its leftmost entry (the Express "trust proxy" count rule); no header or a malformed entry yields the peer. `X-Real-IP`/`CF-Connecting-IP` are not consulted in this mode. Unset keeps the CIDR walk unchanged.
- Docs: env reference row and the edge guide paragraph.
- Test: `TestExtractClientIP_HopCount` (a VPN client 10.9.0.7 inside the trusted 10/8 sending `X-Forwarded-For: 203.0.113.9` resolves to 10.9.0.7 with hops=1; the CIDR walk returns 203.0.113.9). It fails on the old code (hops ignored). Middleware package passes.
