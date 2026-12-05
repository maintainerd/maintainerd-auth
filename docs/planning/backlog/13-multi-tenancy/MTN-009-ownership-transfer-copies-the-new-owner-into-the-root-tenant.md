# MTN-009: Ownership transfer copies the new owner's regular-tenant account (email, password hash, verified flag) into the root tenant's user pool, outside the transfer transaction

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_member.go` (`UpdateRole`), `internal/user/service_user.go` (`EnsureUserInTenant`) |
| Standard | MTN-001 item 7 (no cross-tenant writes from a regular tenant into the root tenant), OWASP ASVS V4.1.3 |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
When an owner transfers ownership of regular tenant B, `UpdateRole` calls `EnsureUserInTenant(newOwner.UserUUID, rootTenantID)`. `newOwner` is the member's **tenant-B** account. If the root tenant has no active, verified account with that account's current email, a new **root-tenant** account is created as a copy of the tenant-B account: username, email, phone, password hash, `is_email_verified`, `registered` role and default profile.

Tenant B's admins control the tenant-B account. With `user:update` they can change its email, and with the admin verify path they can mark it verified (or the member can verify it themselves). So a regular tenant can mint an active, email-verified account of its choosing in the platform's IT tenant. The copy also runs in its own transaction, so a transfer that fails later still leaves the root account behind.

## Evidence
`internal/tenant/service_member.go:439-456`:
```go
ownerUser, uErr := s.userRepo.FindByID(tu.UserID)   // tu = membership row in tenant B -> the B account
...
if sysTenant != nil {
	if _, pErr := s.userProvisioner.EnsureUserInTenant(ctx, ownerUser.UserUUID, sysTenant.TenantID); pErr != nil {
```
`internal/user/service_user.go:2563-2690`:
- `EnsureUserInTenant` looks for the source's email in the target tenant (root).
- If there is none, it creates `copied := &User{TenantID: targetTenantID, … Password: source.Password, IsEmailVerified: source.IsEmailVerified, Status: active}` plus a root identity, the `registered` role and a profile.
- It runs in `s.db.WithContext(ctx).Transaction(...)`, not the caller's `tx`.

Tenant admins can repoint the B account's email: `internal/user/service_user.go:592-700`, `Update` with `email`. Verification is reset on change, and is re-settable through `VerifyUserEmail` (gRPC `user:update`, `server/grpc_permissions.go:109`) or by the user.

## Impact
An owner of tenant B, together with any admin holding `user:update`, does this:
1. Sets a member's email to `ceo@platform-operator.example` (or a lookalike).
2. Marks it verified.
3. Transfers ownership to that member.

A matching root account now exists with a password the attacker knows. Root IT's membership-candidate list (`GET /users/membership-candidates`) shows it as a platform user. TEN-009-style adoption trusts it as a verified address. Any root-tenant flow that links by verified email (federated login) attaches the real person's future sign-in to the attacker's account.

At minimum the root user pool, which should hold platform IT only, gets entries written by customers. If a same-email root account exists but is unverified or inactive, the transfer fails with 500 instead, so tenant B also gets a lever to block its own transfers.

## Root cause
Transfer reuses member provisioning "to make sure the owner exists in the root pool", which flows data from a regular tenant into the root tenant. Members are sourced from the root pool by design (MTN-006), but a transfer never needs a root account: the new owner already has a tenant-B account and membership.

## Recommended fix
Delete the `EnsureUserInTenant(…, sysTenant.TenantID)` block (`service_member.go:446-456`). Ownership needs only the tenant-B membership and the tenant-B `super-admin` grant, which the same transaction already performs (`:457-475`). Nothing in the codebase reads a root copy of an owner. Confirm with grep: owners are read via `tenant_members` and `IsTenantOwner` in the target tenant only.

Preserves: transfer semantics, the one-owner invariant, super-admin re-grant, events, step-up, and DAT-009 invalidation.

## Acceptance criteria
- [ ] Transferring ownership of a regular tenant creates no row in the root tenant's `users`, `user_identities`, `user_roles` or `profiles`.
- [ ] A transfer to a member whose email has an unverified or inactive same-email root account succeeds.
- [ ] No regular-tenant operation can create or modify a root-tenant user (covered by the MTN-011 path walk).

## Tests to add
- `service_member_test.go`: transfer with a provisioner mock asserts `EnsureUserInTenant` is never called with the root tenant id.
- Real Postgres: count root users before and after a transfer; they must be equal.

## Related
TEN-003, TEN-009, MTN-006, MTN-010, MTN-011.

## Fix 2026-12-03
Deleted the `EnsureUserInTenant(newOwner, rootTenant)` block from `UpdateRole`'s transfer branch. Ownership needs only the tenant's own membership row and the tenant's `super-admin` grant, both already in the transfer transaction; owners are read only through `tenant_members`/`IsTenantOwner` in the target tenant (grep confirmed nothing reads a root copy). A transfer now writes no root-tenant `users`, `user_identities`, `user_roles` or `profiles` row, and a same-email root account (unverified, inactive or absent) no longer affects it. Preserved: transfer semantics, one-owner invariant, super-admin re-grant, events, step-up, DAT-009 invalidation, and MTN-007 recovery.

**Tests (fail without the fix):** the test provisioner now records every `EnsureUserInTenant` call; `TestTenantMemberService_UpdateRole/ownership_transfer_updates_membership_and_IAM_role_atomically` and the MTN-007 recovery test assert none is made (both failed against the previous `service_member.go` via `-overlay`). Real-Postgres root-user count: not added (the unit assertion covers the only call site).

**DB:** none.
