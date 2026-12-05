# PLT-001: Pre-auth tenant IP allowlist is enforced for the tenant named by the request host/Origin, not the tenant being authenticated, so it is bypassable

> 🔁 **Duplicate of [TEN-001](../04-tenancy-clients-setup/TEN-001-tenant-gates-keyed-on-request-host-are-bypassable.md)** (lead review 2026-10-15). Fix and track on TEN-001; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-001](../04-tenancy-clients-setup/TEN-001-tenant-gates-keyed-on-request-host-are-bypassable.md) |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/middleware/ip_restriction.go`, `request_tenant.go`, `maintenance.go`, `tenant_status.go`, `internal/shared/frontend.go`, `internal/authn/service_client.go`, `internal/server/router.go` |
| Standard | OWASP ASVS 4.0 V1.4.1 / V4.1.1 (access control enforced on a trusted path); CWE-290, CWE-639 |

## Summary
The "authenticate only from these IPs" tenant policy is evaluated against the tenant derived from the request's Host / X-Forwarded-Host / **Origin** header, while the login itself authenticates against whatever tenant owns the `client_id` in the query string. The two are never compared. Anyone holding valid credentials for an IP-restricted tenant can log in from any IP by calling the public API host directly (which is not a "tenant host", so no rules are loaded) or by sending another tenant's Origin. The maintenance and suspended-tenant gates share the same keying and the same bypass.

## Evidence
`internal/platform/middleware/ip_restriction.go:88-100`: no recognized tenant host, or a resolver error, means pass-through.
```go
rt := ResolveRequestTenantTrusted(r)
if !rt.OK {
    // No tenant subdomain on the request → nothing to scope rules to.
    next.ServeHTTP(w, r)
    return
}
tenantID, ok, err := resolver.ResolveTenantIDBySlug(r.Context(), rt.Slug)
if err != nil || !ok {
    next.ServeHTTP(w, r)
    return
}
```
`internal/shared/frontend.go:94-125`: `ResolveTenantHost` recognizes only `APP_FRONTEND_CONSOLE_HOSTNAME` / `APP_FRONTEND_IDENTITY_HOSTNAME` and their one-label subdomains. `APP_PUBLIC_HOSTNAME`, the public data-plane API host on `:8081`, is never a tenant host, so `rt.OK == false`.

`internal/platform/middleware/request_tenant.go:72-76`: when the peer is a trusted proxy, the client-supplied `Origin` is consulted **first**.
```go
if trustAllProxies || isTrustedProxy(remoteAddrIP(r)) {
    candidates = append(candidates, hostFromOrigin(r.Header.Get("Origin")), r.Header.Get("X-Forwarded-Host"))
}
candidates = append(candidates, r.Host)
```
A trusted edge forwards the browser's or attacker's `Origin` unchanged. "Trusted peer" does not make `Origin` trustworthy.

`internal/authn/handler_login.go:60-67` accepts only `?client_id=` (it rejects `tenant_id`). `internal/authn/service_client.go:120-131` then resolves the tenant from `client_id` alone, which the code itself labels "LEGACY behavior — client_id alone determines the tenant". Nothing binds the client's tenant to the request host.

`internal/platform/middleware/ip_restriction_authendpoint_test.go:64` asserts the bypass as intended behaviour: "unrecognized host: nothing to enforce, allowed through".

Causal chain:
1. Tenant `acme` creates an allow-rule for `203.0.113.0/24`.
2. The attacker has an acme user's password and sends `POST https://<APP_PUBLIC_HOSTNAME>/api/v1/login?client_id=<acme client>` from any IP, with no Origin header.
3. `ResolveRequestTenantTrusted` finds no tenant host, so the IP check passes. The maintenance gate (`maintenance.go:83-89`) and status gate (`tenant_status.go:42-46`) pass the same way.
4. `resolvePublicClient` resolves the acme client and the login succeeds, issuing tokens.
5. Variant: on the restricted tenant's own identity host, sending `Origin: https://other.identity.example.com` makes the middleware enforce `other`'s empty ruleset.

## Impact / failure scenario
- Tenant IP allowlists on login, registration, password reset, recovery, magic link and SMS login can be bypassed by anyone with credentials. Credentials are exactly what this control exists to back up.
- Suspended tenants and tenants in maintenance can still mint sessions through the API host, because the status and maintenance gates use the same keying.
- The post-auth `TenantIPRestrictionMiddleware` only protects maintainerd's own cookie routes. Tokens already issued to relying parties are unaffected.

## Root cause
The enforcement tenant is taken from request metadata, chosen on the assumption that legitimate logins always arrive on the tenant subdomain. The tenant actually being authenticated comes from `client_id`. The two derivations are independent and never reconciled. `Origin` is treated as proxy-attested when it is client-controlled.

## Recommended fix
- Enforce IP rules, maintenance and status **for the tenant that owns the resolved client/user**, at the point the service resolves it (inside `resolvePublicClient` / the login services, or in a middleware that resolves `client_id` → tenant first). Keep the host-based check only as an extra layer.
- Alternatively, reject a public credential request whose `client_id` tenant differs from a recognized request-host tenant, and require a recognized tenant host for credential endpoints. Today the API host is unrecognized and treated as "nothing to enforce".
- Never use `Origin` as a security input for tenant selection. At most use `X-Forwarded-Host` from a trusted proxy.
- Fail closed when `ResolveTenantIDBySlug` returns an error (`ip_restriction.go:96`), as `tenant_status.go` already does.

## Acceptance criteria
- [ ] A login, register, reset, magic-link or SMS-OTP request for a client whose tenant has an allow-rule is rejected from a non-matching IP, whatever the Host/Origin (API host, other tenant host, no Origin).
- [ ] A spoofed `Origin` naming another tenant does not change which ruleset is enforced.
- [ ] Suspended and maintenance-mode tenants cannot log in through the API host.
- [ ] A resolver error on the credential surface fails closed.

## Tests to add
- Middleware or integration test: allowlisted tenant, request to `APP_PUBLIC_HOSTNAME` with that tenant's `client_id` from a non-listed IP, expect 403.
- Same request on the tenant's own host with `Origin` of an unrestricted tenant, expect 403.
- Status gate: suspended tenant, login via the API host, expect 403.
- Replace the test at `ip_restriction_authendpoint_test.go:64`, which currently asserts the bypass.

## Related
- 03-authn-mfa-sessions (login and `resolvePublicClient` tenant binding), 04-tenancy-clients-setup (tenant status/maintenance semantics).
- PLT-005 (trusted-proxy defaults decide when `Origin`/`X-Forwarded-Host` are consulted).
