# PLT-016: User email and username uniqueness and lookups are case-sensitive, allowing duplicate accounts per tenant and case-dependent login

> 🔁 **Duplicate of [AUN-005](../03-authn-mfa-sessions/AUN-005-email-addresses-case-sensitive.md)** (lead review 2026-10-15). Fix and track on AUN-005; this ticket is kept for its additional evidence.

| Field | Value |
|---|---|
| Status | ✅ Done (with AUN-005) |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | migration `029_create_users_table.go`, `internal/user/repository_user.go`, `internal/authn/service_register.go`, `internal/authn/service_login.go` |
| Standard | OWASP ASVS V2.1 / V3 (identity uniqueness), CWE-178 (Improper Handling of Case Sensitivity) |

## Summary
`users` enforces `UNIQUE (tenant_id, email)` and `UNIQUE (tenant_id, username)` on the raw values. Every lookup uses `=`, and registration and invite acceptance check duplicates with the same exact-match queries. No code path lowercases or normalises emails before storing or querying (the only `ToLower` on an email is in the email-verification resend lookup). `Alice@Example.com` and `alice@example.com` can therefore be two different accounts in one tenant, and a user who registered with capitals cannot log in when typing lowercase.

## Evidence
`internal/platform/database/migration/029_create_users_table.go:57-58`:
```sql
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_username ON users (tenant_id, username) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_email ON users (tenant_id, email) WHERE deleted_at IS NULL AND email IS NOT NULL;
```
`internal/user/repository_user.go:94-98`: `Where("email = ? AND tenant_id = ?", email, tenantID)` (and `FindByUsernameAndTenantID` at `:110`).
`internal/authn/service_register.go:476,492,690,707`: duplicate checks via those exact-match finders.
`internal/authn/service_login.go:142-157`: `findLoginUser` uses the same finders.
`grep -rn "ToLower(.*[Ee]mail" internal` finds only `internal/authn/service_email_verification.go:212`, and `:261` already uses `EqualFold`, which shows the inconsistency.

## Impact / failure scenario
- Duplicate identities for one mailbox: support confusion, and duplicate-account takeover risk where downstream systems key on the lowercased email (for example an RP merging accounts by email, or federation JIT linking by `email` claim, which IdPs typically return lowercased).
- Login failures that depend on capitalisation. Lockout counters keyed on `tenant:usernameOrEmail` can be split across case variants, weakening lockout (`service_login.go:231`).
- Invite/registration flows that check "already registered" can be bypassed with a case variant.

## Root cause
No canonical form was defined for identifiers. The schema relies on byte equality.

## Recommended fix
- Normalise emails (trim + lowercase the whole address; local-part case-sensitivity is theoretical) on every write and read path, in a single helper used by DTO validation and repositories.
- Change the indexes to `UNIQUE (tenant_id, lower(email))` (or `citext`) and query with `lower(email) = lower(?)`. The migration policy allows editing the create migration in place pre-release.
- Decide and document the username policy (case-insensitive is the norm for IdPs) and apply the same treatment.
- Normalise the lockout and rate-limit identifier.

## Acceptance criteria
- [ ] Registering `A@x.io` then `a@x.io` in the same tenant returns 409.
- [ ] Logging in with any capitalisation of the registered email succeeds.
- [ ] The DB rejects a case-variant duplicate inserted directly (index-level guarantee).

## Tests to add
- Repository integration test for the functional unique index.
- Register and login service tests with mixed-case inputs.

## Related
- 06-idp-users-privacy (user model, federation linking by email), 03-authn-mfa-sessions (lockout identifiers).

## Fix 2026-11-28 (second pass)
Fixed in commit `8daeb013` (covers AUN-005 too):
- Migration 029: `uq_users_tenant_email` is `(tenant_id, lower(email))` (still excluding NULL/'' per DAT-007), and `uq_users_tenant_username` is `(tenant_id, lower(username))`. Usernames are case-insensitive, as is the norm for IdPs. The database itself now rejects a case-variant duplicate.
- Every user lookup by email or username compares `lower(col) = lower(?)`: `user.FindByEmailAndTenantID` and `FindByUsernameAndTenantID` (used by login, register, invite and the authn adapters), plus the idp and oauth adapters in `internal/app`. The queries use the functional indexes. Stored values keep the case the user typed, for display.
- Tests: `TestUserIdentifiersUniqueIgnoringCase` (runner, real Postgres): `alice@example.com` and `ALICE` are refused after `Alice@Example.com`/`Alice`, and the case-insensitive lookup finds the row. It failed on the old index. `TestUserRepository_FindByEmailAndTenantID` now expects the `lower()` predicate.
Not done: case-folding the lockout and rate-limit identifier (AUN-013).
Existing dev DB: recreate it, or drop and recreate the two indexes as above (fails if case-variant duplicates already exist).
