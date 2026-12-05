# IDP-005: Any holder of `user:update` can take over more-privileged accounts (super-admins, the tenant owner) — credential, email, identity and status operations have no target-privilege check

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_user.go` (`SetPassword`, `Update`, `VerifyEmail`, `SetStatus`, `RemoveUserRole`, `AdminLinkIdentity`), `internal/user/routes.go` |
| Standard | OWASP ASVS V4.1.3 (least privilege) / V4.2 (vertical privilege escalation); NIST SP 800-53 AC-6 |

## Summary
Role *grants* are protected by `assertCanGrantRoles` ("may I edit users?" must not mean "may I make anyone a super-admin"), but the operations that take over an *existing* account are not. A custom role holding `user:update` (e.g. a helpdesk role) can set a permanent password on a super-admin or the tenant owner, repoint their email, mark it verified, suspend them, or strip their roles. The only checks are tenant membership and step-up of the *actor*; nothing compares the target's privileges with the actor's, and only `DeleteByUUID` protects tenant owners.

## Evidence
`assertCanGrantRoles` exists and states the principle, but is applied only to role assignment: `internal/user/service_user.go:1236-1274`.
`SetPassword` — tenant checks only, then sets the credential (`temporary` may be false):
`internal/user/service_user.go:1901-1925`
```go
user, err := s.userRepo.FindByUUID(userUUID, "UserIdentities.Tenant")
...
if !userHasTenantAccess(user, tenantID) { ... }
actor, err := s.userRepo.FindByUUID(actorUserUUID, "UserIdentities.Tenant")
...
if err := ValidateTenantAccess(actor, user.UserIdentities[0].Tenant); err != nil { return err }
policy := secpolicy.LoadPasswordPolicy(s.securitySettingRepo, user.TenantID)
```
`Update` (email change) resets `is_email_verified` (`:643-656`, "Leaving is_email_verified set turned 'user:update' into an account-takeover primitive"), but `PATCH /users/{uuid}/verify-email` (`routes.go:339`, `user:update`, **no step-up**) sets it back with no actor at all (`service_user.go:898-920`) — undoing that fix. The same RPC exists on gRPC without an actor (IDP-002).
`SetStatus` (`:819-860`) — no owner or hierarchy guard; suspending the owner is allowed. `RemoveUserRole` (`:1387`) takes no actor parameter. `AdminLinkIdentity` (`:2042`) lets the operator attach any `sub` (currently blocked only by IDP-025's CHECK-constraint bug; once fixed it is another takeover path: link a `sub` you control at a tenant IdP, then sign in through it).
Owner protection exists only on delete: `service_user.go:1032-1053`.

Chain (helpdesk role with `user:update`, after its own step-up): `PUT /users/{owner}/password {temporary:false}` → sign in as the owner (unless the owner has MFA) → full tenant control. Or: `PUT /users/{owner}` with attacker email → `PATCH …/verify-email` → forgot-password to attacker inbox.

## Impact / failure scenario
Vertical privilege escalation from any delegated user-management role to super-admin/owner of the tenant; denial of service against the owner (suspend, role removal). Tenants cannot safely delegate user administration.

## Root cause
Authorization is modelled as "permission on the user resource within the tenant" with no notion of the target's privilege level, except for the single grant path.

## Recommended fix
1. Add `assertCanManageUser(actor, target, tenant)`: refuse when the target holds any elevated permission the actor does not hold (reuse `EffectivePermissionNames` + `FirstUnheldElevatedPermission`), and refuse non-owners acting on the tenant owner. Apply to `SetPassword`, `Update`, `VerifyEmail`, `VerifyPhone`, `SetStatus`, `ForcePasswordChange`, `RemoveUserRole`, `AdminLinkIdentity`, `UnlinkUserIdentity`, session revocation and erasure requests.
2. Require an actor (and step-up) for `VerifyEmail`/`VerifyPhone` on REST and gRPC; prefer "send verification" over "mark verified".
3. Notify the target (and owner) on admin password set, email change and identity link.

## Acceptance criteria
- [ ] An actor without `X` cannot set the password, email, verification flags, status or identities of a user who holds `X` (for every elevated `X`).
- [ ] Only the owner (or the system control plane) can modify the tenant owner.
- [ ] `verify-email`/`verify-phone` require an actor and step-up.

## Tests to add
- `service_user_admin_test.go`: helpdesk actor vs super-admin target for each listed operation → Forbidden; equal-privilege target → allowed.
- Owner target with non-owner actor → Forbidden.

## Related
- IDP-002 (gRPC handlers lack tenant binding and actors), IDP-025 (admin link currently broken), IDP-008 (membership mapping grants super-admin).
- Area 05 (IAM) — elevated-permission catalogue.

## Fix 2026-11-28
- New `assertCanManageUser(repo, actor, target, tenantID)` in `service_user.go`: acting on yourself is allowed. Otherwise the tenant owner can be managed only by the owner, and a target holding an elevated permission the actor does not hold is refused (`EffectivePermissionNames` + `shared.FirstUnheldElevatedPermission`, the same rule as `assertCanGrantRoles`; fails closed). New repo method `UserRepository.IsTenantOwner`.
- Applied to `SetPassword`, `Update`, `SetStatus`, `AdminLinkIdentity`, `VerifyEmail`, `VerifyPhone`.
- `VerifyEmail`/`VerifyPhone` now take an actor (resolved and tenant-checked). REST `PATCH /users/{uuid}/verify-email|verify-phone` now require `RequireStepUp` and an authenticated user (401 otherwise). gRPC `VerifyUserEmail`/`VerifyUserPhone` take the actor from the token (`userGRPCActor`), like `UpdateUser`, so service-only tokens can no longer call them.
- Preserved: equal-or-higher-privileged actors, and targets without elevated permissions, behave as before. The existing owner guards on delete and on super-admin role removal are unchanged.
- Tests: `TestAssertCanManageUser` (helpdesk vs super-admin refused, equal privilege allowed, unprivileged target allowed, non-owner vs owner refused, owner on self allowed), `TestUserService_ManageOperationsRefuseMorePrivilegedTarget` (one sub-test per guarded operation). Both fail without the fix.
- **Left open:** `RemoveUserRole` and `ForcePasswordChange` take no actor yet (the owner's super-admin role is already protected). `AdminUnlinkIdentity` lives outside `internal/user`. Session revocation, erasure requests and the target/owner notifications (fix step 3) are not done.

## Fix 2026-11-28 (sweep)
- `RemoveUserRole` and `ForcePasswordChange` (`internal/user/service_user.go`) now take the acting user and run `assertCanManageUser` (same rule as Update/SetStatus: self allowed; the owner only by the owner; a target holding an elevated permission the actor lacks is refused). REST handlers answer 401 without an acting user; gRPC takes the actor from the token (`userGRPCActor`), so service-only tokens can no longer call them.
- Preserved: the owner's super-admin role guard, tenant checks and audit rows are unchanged.
- Tests: `TestUserService_ManageOperationsRefuseMorePrivilegedTarget/{RemoveUserRole,ForcePasswordChange}` (new subtests; the old signatures had no actor, so the operations went through), `TestUserHandler_ForcePasswordChange/no_acting_user_returns_401`.
- Left open: `AdminUnlinkIdentity` (outside `internal/user`), revoking the target's sessions and the target/owner notifications (fix step 3).

## Fix 2026-11-28 (sweep 4)
- New `UserService.AssertCanManage` (target in the tenant + `assertActorCanManageUser`). It now fronts the three admin actions that lived outside the service: `UnlinkUserIdentity` (before `AdminUnlinkIdentity`), `RevokeUserSession` and `RevokeAllUserSessions` (which now also require an acting user, 401 otherwise). `DataErasureHandler.RequestAdmin` loads the acting admin and runs `assertCanManageUser` before creating the request.
- Preserved: self-service actions, equal/higher-privileged admins, tenant scoping and audit rows.
- Tests: `TestUserHandler_UnlinkUserIdentity/more_privileged_target_returns_403` (unlink and revoke-all refused, nothing unlinked), `TestDataErasureHandler_RequestAdmin_RefusesTheOwner`. Both fail on the old code. Existing erasure tests now sign in an acting admin.
- Left open: notifying the target/owner on admin password set, email change and identity link (needs notification templates).

## Fix 2026-12-03
- Security-change notices, Keycloak-style (UPDATE_PASSWORD / UPDATE_TOTP / REMOVE_TOTP / IDENTITY_PROVIDER_LINK event emails). New `email.SendSecurityNotice` (`internal/platform/email/security_notice.go`) renders the newly seeded template `user:security:notice` (`{{.Change}}`, `{{.LogoURL}}`; editable in the console like the other templates) and falls back to a built-in message when a tenant has none. Best effort: a mail failure is logged and never undoes the change.
- The target is notified on: admin password set (`userService.SetPassword`), admin identity link (`AdminLinkIdentity`), self-service password change and reset, every MFA change (TOTP enroll/disable, SMS and email-OTP enroll/disable, WebAuthn register/delete, backup-code regeneration, self and admin MFA reset), self-service identity link (`attachResolvedIdentity`, both OIDC and OAuth2-only). Admin email change already mailed the previous address (`notifyEmailReplacedByAdmin`).
- Preserved: the operations, their audit rows and session revocations are unchanged; accounts without an email get no mail.
- Commit shared with IDP-022 (`4148693f`).
- Tests: `TestSendSecurityNotice`, `TestMFAService_FactorChangesNotifyTheOwner`, `TestAccountService_IdentifierChangesNotifyTheOwner/*` (all fail without the calls).
- Existing tenants: the template is seeded for new tenants; an existing tenant uses the built-in fallback until the seeder runs.
