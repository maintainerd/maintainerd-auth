# AUN-005: Email addresses are stored and matched case-sensitively, so one mailbox can hold several accounts and password reset silently targets none of them

| Field | Value |
|---|---|
| Status | ✅ Done (fixed under PLT-016, commit 8daeb013) |
| Type | Bug · Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/validation_register.go`, `internal/authn/service_register.go`, `internal/user/repository_user.go`, `internal/platform/database/migration/029_create_users_table.go` |
| Standard | OWASP ASVS v4 V2.1.x / V2.5.x (credential recovery reliability), V4.3; RFC 5321 §2.4 (domain part is case-insensitive) |

## Summary
Registration stores the email exactly as typed (only control characters and surrounding whitespace are stripped), the uniqueness index is a plain `(tenant_id, email)` index, and every lookup uses `WHERE email = ?` — a case-sensitive comparison in PostgreSQL. `Alice@Example.com` and `alice@example.com` are therefore two distinct accounts in the same tenant, and a user who signs up with one casing and later types another cannot log in, cannot receive a password-reset mail, and gets a "no account found" from magic-link.

## Evidence

Sanitization does not normalize case (and `SanitizeInput` only strips NULs, control characters and outer whitespace — `internal/platform/security/security.go:207`):

`internal/authn/validation_register.go:15`
```go
	r.Username = security.SanitizeInput(r.Username)
	...
	if r.Email != nil {
		*r.Email = security.SanitizeInput(*r.Email)
	}
```

Storage is verbatim — `internal/authn/service_register.go:538`:
```go
		if email != nil && *email != "" {
			newUser.Email = *email
		}
```

Lookups are exact-match — `internal/user/repository_user.go:94`:
```go
func (r *userRepository) FindByEmailAndTenantID(email string, tenantID int64) (*User, error) {
	var user User
	err := r.DB().
		Where("email = ? AND tenant_id = ?", email, tenantID).
```

The uniqueness constraint is on the raw column, with no `lower()` expression and no `citext` — `internal/platform/database/migration/029_create_users_table.go`:
```sql
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_email ON users (tenant_id, email) WHERE deleted_at IS NULL AND email IS NOT NULL;
```

Only one flow normalizes, which proves the inconsistency rather than fixing it — `internal/authn/service_email_verification.go:212`:
```go
	emailAddr = strings.TrimSpace(strings.ToLower(emailAddr))
```
…and it then compares with `strings.EqualFold` (`:261`), so verification works across casings while registration, login, reset and magic-link do not.

Downstream consequences, each traced:
- `service_register.go:491` — the duplicate-email guard calls the same case-sensitive finder, so `Bob@x.com` registers cleanly alongside an existing `bob@x.com`.
- `service_login.go:148` — `findLoginUser` falls back to `FindByEmailAndTenantID`, so login by email requires the exact original casing.
- `service_forgot_password.go:116` — a casing mismatch yields `user == nil`, which the flow deliberately treats as "do not reveal", so the response is a cheerful "if an account with that email exists…" and no mail is ever sent.
- `service_magic_link.go:121` — a casing mismatch returns `apperror.NewNotFound("no account found with that email address")`.
- `handler_account.go` / `InitiateEmailChange` — a user can change their email to a differently-cased duplicate of someone else's.

## Impact / failure scenario
1. **Credential-recovery denial.** A user who registered as `First.Last@Company.com` and later types `first.last@company.com` into forgot-password receives the generic success message and no email, forever. This is the single most common support-path failure in an IdP and it is silent by construction.
2. **Duplicate accounts per mailbox.** Two accounts in one tenant own the same real mailbox. Both can complete email verification (the verifier is case-insensitive), so both end up `is_email_verified = true` for the same inbox — which undermines every downstream decision that treats a verified email as an identity key (account linking, invite matching, IdP JIT email collision handling).
3. **Account-takeover adjacency.** Where another subsystem matches on a verified email (social-login linking, invites), the attacker-controlled casing variant is a second "verified owner" of the same address.

## Root cause
No canonicalization step on the way in, and no case-insensitive constraint or lookup on the way out. The normalization that does exist was added only inside the verification comparison, so the defect is invisible in that one test path.

## Recommended fix
- Canonicalize at the boundary: lower-case the whole address on write (and on every lookup key). Keep a display copy if the original casing must be preserved for mail rendering; the identity key must be the canonical form.
- Make the database agree: change the unique index to `(tenant_id, lower(email))` (or migrate the column to `citext`) and the lookups to `WHERE lower(email) = lower(?)`, in the one canonical create migration per the repo's migration rules.
- Apply the same decision to `username` deliberately — document whether usernames are case-sensitive, and make the uniqueness index match that answer (today `(tenant_id, username)` is also raw).
- Decide and document a Unicode normalization form (NFKC is the usual choice) for both fields so homoglyph/compatibility variants cannot produce two "identical-looking" accounts.
- Plan a one-off reconciliation for existing duplicates before enforcing the new constraint.

## Acceptance criteria
- [ ] Registering `A@B.com` when `a@b.com` exists in the same tenant is rejected by the duplicate guard and by the DB constraint.
- [ ] Login, forgot-password, magic-link and SMS/email verification all resolve the account regardless of the casing typed.
- [ ] The users table has a case-insensitive uniqueness guarantee for `(tenant_id, email)`.
- [ ] Username case/Unicode policy is documented and enforced consistently.

## Tests to add
- `internal/authn/service_register_test.go`: mixed-case duplicate email → conflict.
- `internal/authn/service_login_test.go`: user stored lower-case authenticates when the login form supplies mixed case.
- `internal/authn/service_forgot_password_test.go`: mixed-case address still dispatches the reset mail.
- `internal/user/repository_user_test.go` (integration): the case-insensitive unique index rejects the duplicate.

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [PLT-016](../07-platform-infra/PLT-016-user-email-and-username-uniqueness-is-case-sensitive.md), [IDP-026](../06-idp-users-privacy/IDP-026-emails-unique-and-matched-case-sensitively.md)
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [PLT-016](../07-platform-infra/PLT-016-user-email-and-username-uniqueness-is-case-sensitive.md)
- AUN-006 (magic-link enumeration) — the same lookup is the oracle there.
- Area 04 (IdP federation & user management) — JIT provisioning and account linking match on email and inherit this defect.

## Fix 2026-11-28
Commit c422d524. `FindByEmailAndTenantID` in `internal/user/repository_user.go`, `internal/app/adapters_oauth.go` and `internal/app/adapters_idp.go` compares `lower(email) = lower(?)`. `uq_users_tenant_email` is now `(tenant_id, lower(email))` (edited in `029_create_users_table.go`). The duplicate guard, login by email, forgot password, magic link, email change and IdP email matching all go through these finders, so they resolve the account whatever casing is typed. The DB rejects a casing-variant duplicate.
- Preserved: the stored casing (used for display and mail), the DAT-007 empty-email rule, and the partial-index predicate.
- Username policy: usernames stay case-sensitive (unchanged). No Unicode normalisation was added.
- Test: `TestUserRepository_FindByEmailAndTenantID/success` now requires the `lower()` SQL. It fails without the fix.
- DB: `DROP INDEX uq_users_tenant_email; CREATE UNIQUE INDEX uq_users_tenant_email ON users (tenant_id, lower(email)) WHERE deleted_at IS NULL AND email IS NOT NULL AND email <> '';` Existing casing duplicates must be reconciled first, or the CREATE fails.

## Fix 2026-11-28 (second pass)
Fixed in commit `8daeb013` (covers AUN-005 too):
- Migration 029: `uq_users_tenant_email` is `(tenant_id, lower(email))` (still excluding NULL/'' per DAT-007), and `uq_users_tenant_username` is `(tenant_id, lower(username))`. Usernames are case-insensitive, as is the norm for IdPs. The database itself now rejects a case-variant duplicate.
- Every user lookup by email or username compares `lower(col) = lower(?)`: `user.FindByEmailAndTenantID` and `FindByUsernameAndTenantID` (used by login, register, invite and the authn adapters), plus the idp and oauth adapters in `internal/app`. The queries use the functional indexes. Stored values keep the case the user typed, for display.
- Tests: `TestUserIdentifiersUniqueIgnoringCase` (runner, real Postgres): `alice@example.com` and `ALICE` are refused after `Alice@Example.com`/`Alice`, and the case-insensitive lookup finds the row. It failed on the old index. `TestUserRepository_FindByEmailAndTenantID` now expects the `lower()` predicate.
Not done: case-folding the lockout and rate-limit identifier (AUN-013).
Existing dev DB: recreate it, or drop and recreate the two indexes as above (fails if case-variant duplicates already exist).
