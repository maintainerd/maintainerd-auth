# IDP-009: `GET /users/membership-candidates` exposes the whole system-tenant user directory (UUID, username, email, full name) to every tenant's admins

> 🔁 **Duplicate of [TEN-002](../04-tenancy-clients-setup/TEN-002-any-tenant-admin-can-list-and-copy-system-tenant-users.md)** (lead review 2026-10-15). Fix and track on TEN-002; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-002](../04-tenancy-clients-setup/TEN-002-any-tenant-admin-can-list-and-copy-system-tenant-users.md) |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_user.go` (`ListMembershipCandidates`), `internal/user/routes.go`, `internal/setup/seeder/004_permission.go` |
| Standard | OWASP API3:2023 (excessive data exposure) / ASVS V4.2 (tenant isolation); GDPR Art. 5(1)(c) data minimisation, Art. 32 |

## Summary
The membership picker lists *all active users of the system tenant*. It is guarded by `tenant:member:create`, a permission deliberately seeded into **every** tenant (a test asserts it is not system-only), so any regular tenant's super-admin can page through and search (unescaped `LIKE`) the platform tenant's users with their emails and names. The function comment claims the endpoint "cannot be pointed at an arbitrary tenant" — true, but it is always pointed at the most sensitive one. Tenant-less hosts resolve to the system tenant, so depending on deployment this is the platform operators' staff directory and/or every end user who signed up on the default host.

## Evidence
`internal/user/service_user.go:1807-1847`
```go
// ListMembershipCandidates lists active SYSTEM-tenant users.
...
systemTenant, err := s.tenantRepo.FindSystem()
...
result, err := s.userRepo.FindPaginated(UserRepositoryGetFilter{
	TenantID: &systemTenant.TenantID,
	Search:   search,
	Status:   []string{shared.StatusActive},
	...
out[i] = MembershipCandidateDTO{ UserUUID: u.UserUUID, Username: u.Username, Email: u.Email, Fullname: profileFullname(u.Profile) }
```
`internal/user/routes.go:306-307` — `PermissionMiddleware([]string{"tenant:member:create"})`.
`internal/setup/seeder/004_permission.go:16-24, 211` — `tenant:member:create` is not in `systemOnlyPermissions`; `004_permission_enforcement_test.go:147-153` asserts it must reach non-system tenants.
Search uses raw `%term%` without escaping `%`/`_` (`internal/user/repository_user.go:357-362`).

## Impact / failure scenario
Cross-tenant disclosure of PII (emails, names, account UUIDs) of the platform tenant to any customer tenant admin; ready-made target list for phishing platform operators; UUIDs aid other IDOR probing.

## Root cause
"Who may add members" was modelled as a per-tenant admin capability while the candidate pool is global, and the endpoint returns the pool rather than resolving a specific, already-known user.

## Recommended fix
1. Replace the browse API with an exact lookup: the tenant admin enters an email/username and the server returns at most one match (or an invite flow that emails the person), with rate limiting.
2. If browsing is required, restrict it to the system tenant's own admins (or the control plane), i.e. add `tenant:member:create` to `systemOnlyPermissions` and give regular tenants an invite-by-email path instead.
3. Return only the minimum fields (no email in list results), and escape `LIKE` wildcards.

## Acceptance criteria
- [ ] A non-system tenant admin cannot enumerate system-tenant users.
- [ ] Member addition by a non-system tenant admin works via exact match or invite.

## Tests to add
- Handler/service test: caller from a non-system tenant → 403 (or exact-match only, max 1 result).
- Repository test: search with `%`/`_` is treated literally.

## Related
- 🔁 Duplicate of TEN-002 (area 04), which additionally covers copying the listed user's password hash into the caller's tenant.
- Area 04 (tenancy/members) — membership model.
- IDP-008 (membership binds by email).
