# IDP-026: Email addresses are stored, unique-indexed and matched case-sensitively, so `Alice@corp.com` and `alice@corp.com` are different accounts and federated email-collision detection misses case variants

> 🔁 **Duplicate of [AUN-005](../03-authn-mfa-sessions/AUN-005-email-addresses-case-sensitive.md)** (lead review 2026-10-15). Fix and track on AUN-005; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | 🔁 Duplicate of [AUN-005](../03-authn-mfa-sessions/AUN-005-email-addresses-case-sensitive.md) |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/database/migration/029_create_users_table.go`, `internal/app/adapters_idp.go` (`FindByEmailAndTenantID`), `internal/user/repository_user.go`, `internal/authn/service_register.go`, `internal/idp/service_federation.go` (`provisionUser`) |
| Standard | RFC 5321 §2.4 / RFC 5322 (domain is case-insensitive; local part case-insensitive in practice); OWASP ASVS V2.1 / V5.1 (canonicalize before uniqueness checks) |

## Summary
No code path canonicalizes email addresses before storing or comparing them, and the uniqueness index is on the raw column. Self-registration, admin creation and federation JIT therefore accept `Alice@Corp.com` next to an existing `alice@corp.com` in the same tenant. For federation this defeats the "never silently create a second account for an existing email" control: an upstream that returns a differently-cased address (Google/Entra normalize case; users often register with capitals) misses the collision check and JIT-provisions a duplicate, verified account for the same mailbox. Email verification, by contrast, compares with `EqualFold`, so the system is internally inconsistent.

## Evidence
`internal/platform/database/migration/029_create_users_table.go` — `CREATE UNIQUE INDEX … uq_users_tenant_email ON users (tenant_id, email) WHERE deleted_at IS NULL AND email IS NOT NULL;` (raw column, no `lower()`).
Federation collision lookup — exact match:
`internal/app/adapters_idp.go:36-40`
```go
func (r *idpUserRepo) FindByEmailAndTenantID(email string, tenantID int64) (*idp.User, error) {
	var u idp.User
	err := r.DB().Joins("JOIN user_identities ON user_identities.user_id = users.user_id").
		Where("users.email = ? AND user_identities.tenant_id = ?", email, tenantID).
```
Same exact matching in `internal/user/repository_user.go:94-99` and `internal/app/adapters_oauth.go:140` (in-flight file); registration collision check `internal/authn/service_register.go:492` uses it. A repository-wide `grep` finds no `ToLower`/`lower(email)` normalization on any write path; only `internal/authn/service_email_verification.go:212,261` lowercases/`EqualFold`s for comparison.
`internal/idp/service_federation.go:1525-1541` — collision check is the exact-match lookup above, then JIT creates a new user (`:1583-1592`) with `IsEmailVerified` possibly true (IDP-007/006).

## Impact / failure scenario
- Duplicate accounts for one mailbox in a tenant (password + federated, or two registrations differing in case), each possibly `email_verified=true` → relying parties that key on email merge or confuse them; admins see two users.
- The federation collision → account-link safeguard is skipped for case variants, so a second account is silently created instead of offering a link.
- Password login / forgot-password / magic link fail for users who type their address in a different case (support load, perceived lockout).

## Root cause
No canonical form for emails anywhere in the write path; uniqueness delegated to a case-sensitive index.

## Recommended fix
1. Canonicalize on every write and lookup: trim, lowercase the domain, and (product decision, recommended) lowercase the local part; apply in one helper used by register, admin create/update, email change, invite, federation JIT and all `FindByEmail*` lookups.
2. Change the unique index to `(tenant_id, lower(email))` (edit migration 029 in place per repo rule) and query with `lower(email) = lower(?)`.
3. One-off report of existing case-duplicates per tenant for admin resolution.
4. Consider rejecting/normalizing Unicode confusables in the local part (IDNA for domain).

## Acceptance criteria
- [ ] Registering/creating `Alice@Corp.com` when `alice@corp.com` exists in the tenant is rejected.
- [ ] Federated sign-in with `ALICE@corp.com` hits the collision path for an existing `alice@corp.com`.
- [ ] Login/forgot-password accept any case of the stored address.

## Tests to add
- `service_federation_test.go`: `provisionUser` with case-variant email → `errEmailCollision`.
- Register/admin-create validation tests for case-variant duplicates.
- Repository test for case-insensitive `FindByEmailAndTenantID`.

## Related
- 🔁 Duplicate of AUN-005 (area 03) / PLT-016 (area 07). This ticket adds the federation impact: JIT email-collision detection misses case variants.
- IDP-013 (username derivation), IDP-003 (collision → link flow).
- Area 03 (authn) — login/forgot-password lookups.
