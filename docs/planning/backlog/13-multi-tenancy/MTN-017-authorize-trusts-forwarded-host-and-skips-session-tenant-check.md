# MTN-017: Authorize binds the client to the tenant named by untrusted Origin/X-Forwarded-Host, and once the host is recognised it no longer checks the client against the session's tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code; redemption is blocked downstream) |
| Mode | Both |
| Component | `internal/oauth/service_authorize.go` (`resolveRequestTenantID`, tenant binding), `internal/platform/middleware/request_tenant.go` (`RequestTenantMiddleware`) |
| Standard | RFC 6749 §10.12, MTN-001 item 6 (one resolution rule, trusted inputs only) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
`RequestTenantMiddleware` stores a tenant derived from the **untrusted** chain: `Origin`, then `X-Forwarded-Host`, then `Host`. The pre-auth gates deliberately use `ResolveRequestTenantTrusted` instead. Authorize then uses the stored tenant like this:
- if the host resolves, it checks `client.TenantID == hostTenant`;
- **only otherwise** does it check `client.TenantID == sessionTenant`.

A caller that controls those headers (any non-browser client replaying a session cookie, or a misconfigured proxy) can name tenant B's host. That passes the host check for B's client while the session belongs to tenant A. Today the minted code cannot be redeemed: `FindByUserIDAndClientReachable` joins the identity to the client's tenant. So this is a defence-in-depth gap, not an exploit.

## Evidence
`internal/oauth/service_authorize.go:285-293`:
```go
if requestTenantID, ok := resolveRequestTenantID(ctx, s.tenantResolver); ok {
	if client.TenantID != requestTenantID { ... }
} else if client.TenantID != tenantID {
	return nil, apperror.NewOAuthInvalidRequest("unknown client_id")
}
```
- `:61-88`: `resolveRequestTenantID` reads `middleware.RequestTenantFromContext`.
- `internal/platform/middleware/request_tenant.go:49-64` (untrusted chain) versus `:75-90` (trusted).
- `:219-224`: the middleware uses the untrusted one.

## Impact
Low. It rests on the token endpoint's reachability join. If that join ever loosens, a session from tenant A can obtain a code for tenant B's client.

## Root cause
Two resolution functions exist, and the security-relevant caller uses the hint version. The two checks are alternatives instead of both applying.

## Recommended fix
- Require **both**: `client.TenantID == sessionTenant` always, and `== hostTenant` when the host resolves.
- Resolve the host with `ResolveRequestTenantTrusted`. Keep the untrusted resolver only for non-security hints (branding), or remove it once MTN-005's `Scope` covers anonymous requests.

Preserves: the wrong-host redirect (`wrongTenantHost`), legacy behaviour for unrecognised hosts, and system-host binding.

## Acceptance criteria
- [ ] Authorize with a tenant-A session, a forged `X-Forwarded-Host` for B (from an untrusted peer) and B's client is refused before any code is minted.
- [ ] Legitimate subdomain flows are unchanged.

## Tests to add
- `service_authorize_test.go`: session tenant ≠ client tenant with a matching host → refused.
- `request_tenant_test.go`: authorize uses the trusted resolver (forged header from an untrusted peer ignored).

## Related
TEN-001, AUN-*, MTN-005.

## Fix 2026-12-03
- `middleware.RequestTenantMiddleware` (used only by `/oauth`, which means authorize) now uses `ResolveRequestTenantTrusted`. `Origin` and `X-Forwarded-Host` count only from a `TRUSTED_PROXY_CIDRS` / `TRUST_ALL_PROXIES` peer; otherwise only the real `Host` counts. `ResolveRequestTenant` stays for non-security hints.
- `oauthAuthorizeService.Authorize` (which `ContinueAuthorize` also uses): the checks are now cumulative. The client must belong to the session's tenant every time, and also to the host's tenant when the host resolves. Before, a recognised host skipped the session check.

Preserved: the `wrongTenantHost` redirect, the system-host binding, and the behaviour for unrecognised hosts. `PrepareAuthorize` (before login, no session) is unchanged. The dev stack sets `TRUST_ALL_PROXIES=true`, so local subdomain flows behave as before.

Tests:
- `internal/oauth/service_authorize_test.go` `TestOAuthAuthorizeService_RequestHostTenantBinding`: the new subtest "matching host with another tenant's session is refused", plus a system-host case for a foreign session. Two subtests that asserted the old behaviour (a session from another tenant being accepted) now use a matching session.
- `internal/platform/middleware/request_tenant_test.go` `TestRequestTenantMiddleware_StoresInContext`: a forged `X-Forwarded-Host` or `Origin` from an untrusted peer is ignored.

All of these **fail without the fix**.
