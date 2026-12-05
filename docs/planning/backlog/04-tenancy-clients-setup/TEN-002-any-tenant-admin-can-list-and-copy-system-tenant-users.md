# TEN-002: Any tenant's admin can list every system-tenant user (email, username, name) and copy any of them, including their password hash and profile, into their own tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both (Standalone most exposed: the system tenant holds the platform's operators) |
| Component | `internal/user/handler_user.go` / `service_user.go` (`ListMembershipCandidates`, `EnsureUserInTenant`), `internal/tenant/service_member.go` (`CreateByUserUUID`, `authorizeManager`), `internal/setup/seeder/004_permission.go` |
| Standard | OWASP ASVS 5.0 V8.4 (multi-tenant isolation); GDPR Art. 5(1)(c) data minimisation |

## Summary
Tenant membership is modelled as "pick a person from the system tenant's user pool". `GET /users/membership-candidates` lists the system tenant's active users. It is gated by `tenant:member:create`, which every tenant gets (it is not system-only) and every super-admin holds. `POST /tenants/{own}/members` then lets any member of the target tenant add one of those users, and `EnsureUserInTenant` copies the user's email, phone, username, **password hash** and default profile into the caller's tenant. So the admin of an ordinary customer tenant can browse the platform operators' accounts and pull a copy of any of them, with its credential hash, into a tenant they control. The member service's own comment says this kind of copy is "a cross-tenant credential-exfiltration / account-existence oracle"; it blocks it only for non-system users.

## Evidence
`internal/user/routes.go:304-307` and `internal/user/service_user.go:1816-1848` — the system tenant's users are listed for any caller holding the permission:
```go
result, err := s.userRepo.FindPaginated(UserRepositoryGetFilter{
	TenantID: &systemTenant.TenantID,
	Search:   search,
	Status:   []string{shared.StatusActive},
...
out[i] = MembershipCandidateDTO{UserUUID: u.UserUUID, Username: u.Username, Email: u.Email, Fullname: profileFullname(u.Profile)}
```
`internal/setup/seeder/004_permission.go:16-24,211` — `tenant:member:create` is not in `systemOnlyPermissions`, so it is seeded into every tenant and granted to its super-admin.

`internal/tenant/service_member.go:184-193` — adding a non-owner member needs only target-tenant membership. `:205-220` permits copying system-tenant users (and only them).

`internal/user/service_user.go:2467-2477` — the copy carries `Password: source.Password` (`:2472`), `Email`, `Phone` and the verification flags, plus the default profile (`:2513-2527`).

## Impact / failure scenario
- Cross-tenant PII disclosure: every customer tenant's admins can enumerate the operator accounts (emails, names) with substring search. That is a ready-made phishing target list.
- Credential material leaves the system tenant: a copy of an operator's password hash now lives in a tenant whose admins the operator does not control. The copied account authenticates to that tenant with the operator's real password, and the tenant's admins can see its phone, email and profile in their user management.
- Membership is added without the person's consent or any notification.

## Root cause
The "shared system user pool" design treats system-tenant users as public to all tenants, and membership-picking is authorized by target-tenant membership, not by the platform.

## Recommended fix
- Make `tenant:member:create` system-only (add it to `systemOnlyPermissions`), or scope candidates so a non-system admin sees only users already related to their tenant.
- Replace silent copying with an invite-and-accept flow: the person accepts membership and sets or links credentials. Never copy password hashes across tenants. Link identities to the source user instead of duplicating them.
- If the pool model is kept for system admins, at least restrict adding members to system-tenant actors, and notify the added user.

## Acceptance criteria
- [ ] A regular tenant's super-admin gets 403 on `/users/membership-candidates`.
- [ ] A regular tenant's admin cannot add a system-tenant user as a member without that user's acceptance.
- [ ] No code path copies `users.password` between tenants.

## Tests to add
- Route/permission test: regular-tenant super-admin → 403 on candidates.
- `tenantMemberService.CreateByUserUUID` with a non-system actor and a system user → forbidden (or pending invite).
- `EnsureUserInTenant` does not set `Password` on the copy.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-009](../06-idp-users-privacy/IDP-009-membership-candidates-exposes-system-tenant-directory.md)
TEN-009 (same-email adoption), TEN-019 (member removal leaves the copy active). Users area owns `EnsureUserInTenant`.

## Fix 2026-11-28
- `GET /users/membership-candidates`: `UserService.ListMembershipCandidates` now takes the caller's tenant ID and returns 403 unless it is the system tenant. The route permission is unchanged (the seeder in `internal/setup` was out of scope for this change); the check is in the service.
- `tenantMemberService.CreateByUserUUID`: adding a member of any role now requires a system-tenant actor (previously only the owner role did). A tenant's own admin can no longer copy a system-tenant user into their tenant.
- Preserved: system-tenant administrators can still list candidates and add members (including owners) exactly as before; ownership transfer and the rest of the member service are unchanged.
- Tests: `TestUserService_ListMembershipCandidates_SystemTenantOnly`, `TestTenantMemberService_CreateByUserUUID_NonSystemActorForbidden`. Both fail without the fix.
- **Left open:** `EnsureUserInTenant` still copies `password` (and profile) into the target tenant. Members sign in to that tenant with the copied account, and ownership transfer also copies into the system tenant, so removing the hash copy needs the invite/accept + set-credentials flow (a new feature) first. Only platform operators can now trigger the copy. Consent/notification of the added user is also not done. If the console shows "Add member" to regular-tenant admins, they will now get a 403 there.

## Fix 2026-11-28 (sweep)
- Not changed: the member copy lives in `internal/tenant` members, another fixer's area this sweep.

## Fix 2026-11-28 (sweep 4)
- Not changed: `EnsureUserInTenant` still copies the password hash; removing it needs the invite/accept + set-credentials flow for members (a feature) first. Only platform operators can trigger the copy.
