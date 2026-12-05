# TEN-009: Adding someone as a tenant member or owner adopts whatever account in that tenant already has the same email, so a pre-registered account gets owner/super-admin

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code); full takeover needs a tenant whose registration policy or IdP admits unverified emails |
| Mode | Both |
| Component | `internal/tenant/service_member.go` (`CreateByUserUUID`, `Create`), `internal/user/service_user.go` (`EnsureUserInTenant`) |
| Standard | Account pre-hijacking (Sudhodanan & Paverd, USENIX Sec '22); OWASP ASVS 5.0 V6.4 / V8.2 |

## Summary
A system admin adds a person (a system-tenant user, identified by UUID) to tenant X as `owner` or `member`. `EnsureUserInTenant` first looks for any user in X with the same email, and if one exists, uses that row's ID. It does not check that the row belongs to the same person: no check on email-verified state, status, identity provider or credentials. The membership is then created for that row, and for `owner` it is granted the tenant's super-admin role. Whoever created that row (for example by self-registering in X, or through JIT from an IdP that asserts unverified emails) becomes X's owner.

## Evidence
`internal/tenant/service_member.go:222-246` — the target-tenant row is whatever `EnsureUserInTenant` returns:
```go
userID := user.UserID
if s.userProvisioner != nil {
	provisionedID, err := s.userProvisioner.EnsureUserInTenant(ctx, userUUID, tenantID)
	...
	userID = provisionedID
}
...
result, err := s.Create(ctx, tenantID, userID, role, actorUserID)
```
`service_member.go:138-142` — owner ⇒ `GrantRoleByName(..., userID, tenantID, shared.RoleSuperAdmin)`.

`internal/user/service_user.go:2425-2433` — adoption on email match alone:
```go
existing, err := s.userRepo.FindByEmailAndTenantID(source.Email, targetTenantID)
...
if existing != nil {
	span.SetStatus(codes.Ok, "")
	return existing.UserID, nil
}
```
Self-registration is on by default (`internal/secpolicy/defaults_setting.go:74`). With `require_email_verification=false` (a tenant setting), unverified accounts can log in (`internal/authn/service_login.go:163-171`). Registration is also reachable for a `pending` tenant through the host-gate bypass (TEN-001).

## Impact / failure scenario
1. The operator creates tenant `acme` and plans to make `cfo@acme.com` its owner.
2. Before that happens, an attacker registers `cfo@acme.com` in `acme`, which works if the tenant does not require verification, or through a lax federated IdP (see IDP-005).
3. The operator adds the real CFO (system-tenant user) as owner, and the attacker's row receives owner + super-admin.

With default settings (verification required) the attacker's row cannot log in. But the real owner's membership is still bound to a credential they did not set, and the system-tenant password does not work there, which is confusing and a denial of service.

## Root cause
Cross-tenant user "copying" uses email as identity, instead of the source user's UUID/identity or proof that the target row is controlled by the same person.

## Recommended fix
- Never adopt an existing target-tenant row implicitly. If a same-email row exists, refuse with a conflict that tells the operator to link explicitly, or adopt only when it is provably the same person: a previously created copy recorded by `source_user_uuid` / link table, plus `is_email_verified`.
- Record the provenance of copies (a `copied_from_user_id` column or link table) and match on that.
- For `owner`, also require the adopted row to be active and email-verified, and reset its credentials to the source's (or force a password reset) inside the same transaction.

## Acceptance criteria
- [ ] Adding a system user as member/owner of a tenant that already holds an unrelated same-email account fails with 409 and does not grant any role.
- [ ] Re-adding a previously removed member re-uses the recorded copy, not an arbitrary same-email row.

## Tests to add
- `tenantMemberService.CreateByUserUUID` with a pre-existing, unverified, same-email target row → conflict, no `GrantRoleByName` call.
- `EnsureUserInTenant` provenance tests.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-008](../06-idp-users-privacy/IDP-008-tenant-membership-maps-users-by-unverified-email.md)
TEN-001 (registration into pending tenants via the host bypass). Authn area: AUN-007 (session issued to unverified account). IdP area: IDP-005 (unverified email trusted from Microsoft multi-tenant). Users area owns `EnsureUserInTenant`.

## Fix 2026-11-28
Commit 71dacdeb. `userService.EnsureUserInTenant` adopts an existing same-email account in the target tenant only if it is `active` and `is_email_verified`. Anyone could self-register the address unverified, and that row would then have become the member, or for an owner the tenant super-admin. An unverified or inactive same-email row is now a 409 that the operator resolves (verify or remove it). The ownership-transfer copy into the system tenant goes through the same check.
- Test: `TestUserService_EnsureUserInTenant_AdoptsOnlyVerifiedSameEmailRow` (adopt / refuse unverified / refuse inactive). It fails without the fix.
- Not done: provenance tracking (a `copied_from_user_id` column). Credentials are not reset on adoption.
