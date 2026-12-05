# TEN-019: Removing a tenant member deletes only the membership row; the person's copied account in that tenant (password, identity, any roles granted there) keeps working

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_member.go` (`DeleteByUUID`), `internal/user/service_user.go` (`EnsureUserInTenant`), `internal/tenant/routes.go` |
| Standard | OWASP ASVS 5.0 V7.4 (terminate access on de-provisioning) |

## Summary
Adding a system-tenant user as a member creates a full user in the target tenant: a password-hash copy, a built-in identity and the `registered` role, plus `super-admin` for owners. Removing the member deletes only the `tenant_members` row. The copied user, its credentials, identity, sessions, and any roles another admin granted it in that tenant all remain. The person can still sign in to the tenant after being "removed". The route comment states the opposite: "a removal strips a person's access to the tenant".

## Evidence
`internal/tenant/service_member.go:503-507` — the entire removal:
```go
err = s.uow.Do(ctx, func(tx Transaction) error {
	repo := tx.TenantMemberRepository()
	if err := repo.DeleteByUUID(tenantMemberUUID); err != nil {
		return err
	}
```
`internal/user/service_user.go:2445-2505` — what membership created: a user, a `UserIdentity`, and a `registered` role in the target tenant.

`internal/tenant/routes.go:77-79` — "...and a removal strips a person's access to the tenant."

## Impact / failure scenario
An operator removes a departing colleague from tenant X. The colleague's X account still authenticates. If X's admins had given that account extra roles through user management (the usual way a member gains console rights), those rights stay too.

## Root cause
Membership (`tenant_members`) and the tenant-local account are separate records, and only the first is managed by member removal.

## Recommended fix
In the same transaction as the removal, disable the member's copied user in that tenant, or delete it together with its identities, roles and sessions, and revoke its refresh tokens. Alternatively, make the copied account's ability to authenticate depend on an active membership row. Correct the route comment.

## Acceptance criteria
- [ ] After `DELETE /tenants/{X}/members/{m}`, the removed person cannot sign in to X and their existing X sessions/refresh tokens are revoked.
- [ ] Re-adding the person restores access without duplicate accounts.

## Tests to add
- Service test: removal disables/deletes the tenant-local user and revokes sessions (sqlmock or test DB).

## Related
TEN-002 (system-user copying), TEN-009 (same-email adoption).

## Fix 2026-11-28
Commit 2d007ea5. `tenantMemberService.DeleteByUUID` now calls `deactivateRemovedMember` inside the removal transaction. That sets the member's tenant-local user to `inactive` and revokes its `user_sessions` (admin_revoke) and `oauth_refresh_tokens`, so a removed member can no longer sign in to that tenant. Owners still cannot be removed directly.
- Test: `TestTenantMemberService_DeleteByUUID/success_→_commit` now expects the three statements. It fails without the fix.
- Note: a same-email account that was adopted (TEN-009) is the member's account, so it is deactivated too.
