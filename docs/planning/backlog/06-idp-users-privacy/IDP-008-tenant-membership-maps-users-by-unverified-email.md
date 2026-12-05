# IDP-008: Adding a system-tenant user to a tenant binds the membership (and owner super-admin role) to *any* existing account in that tenant with the same email string — verified or not

> 🔁 **Duplicate of [TEN-009](../04-tenancy-clients-setup/TEN-009-adding-a-member-adopts-any-same-email-account-in-the-tenant.md)** (lead review 2026-10-15). Fix and track on TEN-009; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [TEN-009](../04-tenancy-clients-setup/TEN-009-adding-a-member-adopts-any-same-email-account-in-the-tenant.md) |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (code chain traced). Exploitability requires an attacker-controlled account in the target tenant whose email equals the member's (e.g. self-registration with email verification not required, or an account created by a lower-privileged admin) |
| Mode | Both |
| Component | `internal/user/service_user.go` (`EnsureUserInTenant`, `GrantRoleByName`), `internal/tenant/service_member.go` |
| Standard | OWASP ASVS V2.1 / V4.2 (identity binding); OIDC Core §5.7 (email is not a stable identifier) |

## Summary
Tenant membership is granted to system-tenant users. `EnsureUserInTenant` copies the system user into the target tenant, but first looks for an existing target-tenant user by **email string** and, if one exists, returns *that* account's id — without checking that its email is verified or that it has anything to do with the system user. `AddMember` then creates the membership for the returned id and, for the `owner` role, grants it `super-admin`. Whoever registered the operator's address in the target tenant first receives the operator's membership and privileges.

## Evidence
`internal/user/service_user.go:2411-2433`
```go
source, err := s.userRepo.FindByUUID(userUUID)
...
existing, err := s.userRepo.FindByEmailAndTenantID(source.Email, targetTenantID)
...
if existing != nil {
	span.SetStatus(codes.Ok, "")
	return existing.UserID, nil
}
```
`internal/tenant/service_member.go:225-231` — `provisionedID, err := s.userProvisioner.EnsureUserInTenant(ctx, userUUID, tenantID)`; `userID = provisionedID`.
`internal/tenant/service_member.go:137-141` — owner role → `GrantRoleByName(ctx, tx, userID, tenantID, shared.RoleSuperAdmin)`.
`FindByEmailAndTenantID` is an exact string match on `users.email` with no verification predicate (`internal/user/repository_user.go:94-99`); an empty source email matches any user with `email = ''`.

Chain: attacker self-registers in tenant T as `ops@company.com` (T does not require email verification) → platform operator later adds system user `ops@company.com` as owner/admin of T → membership + super-admin land on the attacker's account.

## Impact / failure scenario
Privilege escalation to tenant owner/super-admin by pre-registering an anticipated administrator email; also silent mis-binding when two different people share a mailbox name across systems.

## Root cause
Cross-tenant user correlation is done by mutable, unverified email instead of by an explicit link to the source user (e.g. a `source_user_uuid` / external_id on the copied row).

## Recommended fix
1. Correlate copied users by an immutable reference: store the source system user's UUID on the target-tenant row (`external_id` or a dedicated column) and look up by that.
2. If an email-matching user exists that is *not* linked to the source, refuse with a conflict that an admin must resolve (or require that account's email to be verified **and** the operator to confirm).
3. Never match on empty email.

## Acceptance criteria
- [ ] Adding a member never binds to a target-tenant account that was not created from (or explicitly linked to) the source user.
- [ ] An unverified email match is reported as a conflict, not reused.

## Tests to add
- `service_user_test.go` (`EnsureUserInTenant`): existing unverified same-email user → Conflict; existing linked user → reused; empty email → no match.
- `service_member_test.go`: owner add with pre-registered same-email account → no super-admin grant to that account.

## Related
- 🔁 Duplicate of TEN-009 (area 04) — `EnsureUserInTenant` adopts any same-email account in the target tenant.
- Area 04 (tenancy/members) — `AddMember` flow.
- IDP-026 (case-insensitive email canonicalization), IDP-005.
