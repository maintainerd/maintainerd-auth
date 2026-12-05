# TEN-010: Suspending or deactivating a tenant does not end its sessions or refresh tokens, although the console says "All active sessions will be terminated"

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_tenant.go` (`SetStatusByUUID`, `Update`), `internal/platform/middleware/user_middleware.go`, `internal/oauth/service_token.go` (`findActiveClientByIdentifier`), `web/console/src/pages/tenants/details/components/TenantHeader.tsx` |
| Standard | OWASP ASVS 5.0 V7.4.2 / V7.4.5 (terminate sessions when the account or organization is disabled) |

## Summary
Changing a tenant to `suspended` or `inactive` only writes the status column and emits a `tenant.status_changed` event that nothing in auth consumes. Existing access tokens, refresh tokens, server sessions and session cookies keep working. Requests from an already signed-in user are never re-checked against the tenant's status: user context checks only the user's own status. The token endpoint checks only the client's status. The console's confirmation dialog tells the operator the opposite.

## Evidence
`internal/tenant/service_tenant.go:359-376` — the whole effect of a status change:
```go
if err := txTenantRepo.SetStatusByUUID(tenantUUID, status); err != nil {
	return err
}
...
event.EventTypeTenantStatusChanged, 1, updatedTenant.TenantID,
```
There is no consumer of `EventTypeTenantStatusChanged` anywhere in `internal/` (only `event/constants.go:43,99` and the emitter).

`internal/platform/middleware/user_middleware.go:150-156` — post-auth checks look at the user, never at the tenant:
```go
func userStatusGrantsAccess(w http.ResponseWriter, u *authctx.AuthUser) bool {
	if u == nil || u.Status == "" || u.Status == shared.StatusActive {
		return true
	}
```
`internal/oauth/service_token.go:1133-1147` — refresh / client_credentials resolve the client by `clients.status` only.

`web/console/src/pages/tenants/details/components/TenantHeader.tsx:41,48` — "Are you sure you want to suspend this tenant? All active sessions will be terminated."

## Impact / failure scenario
An operator suspends a compromised or abusive tenant. Every logged-in user and every M2M integration of that tenant keeps working: refresh tokens rotate indefinitely (`/oauth/token` has no tenant gate, TEN-001), management-API sessions keep working on the internal port, and the tenant's own admin can use one of those sessions to reactivate the tenant (TEN-003). The operator is told the opposite.

## Root cause
Tenant lifecycle is enforced only as a pre-auth, host-keyed gate (TEN-001). There is no post-auth tenant-status check and no revocation on the state change.

## Recommended fix
- In `SetStatusByUUID`/`Update`, when status moves away from `active`, revoke in the same transaction: delete or mark the tenant's `oauth_refresh_tokens`, `user_sessions` and outstanding authorization codes, and add the tenant to the JTI/session denylist used by revocation. Alternatively, add a tenant "epoch" that tokens carry and middleware compares.
- Add a post-auth tenant-status check in `UserContextMiddleware`, and in the token service for every grant, cached briefly like the user context.
- Keep the console text accurate, or change it until the revocation exists.

## Acceptance criteria
- [ ] After suspension, a previously issued refresh token for that tenant is rejected (`invalid_grant`).
- [ ] After suspension, an existing access token for that tenant gets 401/403 on both the public and internal APIs within the cache TTL.
- [ ] Reactivation does not resurrect revoked refresh tokens.

## Tests to add
- Service test: `SetStatusByUUID(suspended)` revokes the tenant's refresh tokens/sessions (sqlmock expectations).
- Middleware test: user context for a user of a suspended tenant → refused.
- Token service test: refresh grant for a client of a suspended tenant → `invalid_grant`.

## Related
TEN-001 (pre-auth gates bypassable), TEN-003 (the tenant can un-suspend itself). Authn/sessions area: the session revocation mechanics.

## Fix 2026-11-28
Commit 267729da. When `SetStatusByUUID` moves a tenant away from `active`, it calls `revokeTenantSessions` (`internal/tenant/repository_tenant.go`) inside the same transaction. That sets `revoked_at`/`revoked_reason = admin_revoke` on the tenant's live `user_sessions` and revokes its `oauth_refresh_tokens`. Every session-bound access token is checked against `user_sessions` on each request (`ValidateSessionFromRequest`), so the tenant's users are signed out at once and their refresh fails. New sign-ins and `/oauth/token` were already refused by the TEN-001 tenant gate. Reactivating revokes nothing. Users sign in again.
- Test: `TestTenantService_SetStatusByUUID_RevokesSessionsOnSuspend`. It fails without the fix.
- Residual: tokens that have no session (client_credentials, device, CIBA, exchange) already issued to that tenant live until they expire (short TTL). There is no per-request tenant-status check in `UserContextMiddleware`.
