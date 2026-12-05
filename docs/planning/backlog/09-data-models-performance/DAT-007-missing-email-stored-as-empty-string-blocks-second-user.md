# DAT-007: A missing email is stored as `''` instead of NULL, so each tenant can hold only one email-less user — the next username-only signup or email-less federated login fails or is routed to a stranger's account

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Data integrity |
| Severity | High |
| Confidence | Confirmed (traced in code: nullable column, non-pointer Go field, partial unique index on `email IS NOT NULL`) |
| Mode | Both |
| Component | `users` (migration 029), `internal/user/model_user.go`, projections in `internal/authn/deps.go`, `internal/idp/deps.go`; writers `internal/authn/service_register.go`, `internal/idp/service_federation.go`, `internal/user/service_user.go` |

## Summary
`users.email` and `users.phone` are nullable, and the email uniqueness index excludes only NULL. Every Go `User` struct declares `Email string` and `Phone string`, so a user created without an email is written with `email = ''`. The empty string is a real value for the unique index. The second email-less user in the same tenant hits `uq_users_tenant_email`. Registration allows a missing email, and federation explicitly handles upstream logins with no email, so this happens in normal use (GitHub with a private email, X/Twitter, SAML without a mail attribute).

## Evidence
`029_create_users_table.go:16-17, 58`:
```sql
email                       VARCHAR(255),
phone                       VARCHAR(20),
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_email ON users (tenant_id, email) WHERE deleted_at IS NULL AND email IS NOT NULL;
```
`internal/user/model_user.go:21-22`: `Email string \`gorm:"column:email"\`` / `Phone string`.
`internal/authn/service_register.go:538-540`: `if email != nil && *email != "" { newUser.Email = *email }`; otherwise `Email` stays `""` (email is optional in `validation_register.go:34-45`).
`internal/idp/service_federation.go:1525` (`if email != "" {` collision check), `:1586` (`Email: email,` with `email == ""`), and on the duplicate-key error `:1601`:
```go
existing, lookupErr := txUserRepo.FindByEmailAndTenantID(email, idp.TenantID)   // email == ""
```
That returns the first email-less user and raises an email-collision / account-link request against them.
Admin create: `internal/user/service_user.go:431-443` (`emailStr := ""`).

## Impact / failure scenario
- After one username-only signup, every further username-only signup in the tenant fails with a generic 409.
- The second federated user without an email gets an "account with this email already exists" conflict, or an account-link request that names an unrelated existing user. The flow can never succeed.
- `''` and NULL both mean "no email", so search, export and `FindByEmailAndTenantID("")` behave inconsistently. `EnsureUserInTenant` can adopt the email-less user (IDP-008).

## Recommended fix
1. Make the model fields `*string` (`Email`, `Phone`) in `user.User` and every projection, and write NULL when absent. Alternatively, add a `BeforeSave` hook that maps `""` to NULL.
2. Add `CONSTRAINT chk_users_email_not_blank CHECK (email IS NULL OR btrim(email) <> '')` (and the same for phone) to migration 029, so the DB rejects the ambiguity.
3. Never call `FindByEmailAndTenantID` with an empty value. Return nil early in the repository.
4. Apply the same rule to every nullable column the model maps to a non-pointer (see DAT-017). This one matters most because of the unique index.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | `users.email` / `users.phone` → pointer fields in `user/model_user.go:21-22` | ⬜ Todo |
| 2 | Same in projections `authn/deps.go:109`, `idp/deps.go` (User), `client/deps.go`, `iam/deps.go`, `mfa/deps.go` | ⬜ Todo |
| 3 | Writers: `authn/service_register.go:522-540, 729`, `idp/service_federation.go:1583`, `user/service_user.go:431-443`, `setup/service_setup.go:350` | ⬜ Todo |
| 4 | Blank-value CHECK in migration 029 | ⬜ Todo |
| 5 | Repository guard: empty email → no lookup (`user/repository_user.go:94`) | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Two username-only registrations in one tenant → both succeed, both `email IS NULL` | integration | ⬜ Todo |
| 2 | Two JIT logins without an email → two users, no account-link request | integration | ⬜ Todo |

## Related
PLT-016 / AUN-005 (email and username uniqueness is case-sensitive — same index), IDP-008 (membership maps users by email, including empty), DAT-017.

## Fix 2026-11-28
Done (no writer changes needed):
- Migration 029: `uq_users_tenant_email` also excludes `email = ''`, so any number of email-less users can live in one tenant.
- `FindByEmailAndTenantID("")` returns nil without a query in `user/repository_user.go` and the idp and oauth adapters (`app/adapters_idp.go`, `app/adapters_oauth.go`). A blank email never resolves to a stranger's account (federation duplicate path, `EnsureUserInTenant`).

Tests: `TestEmaillessUsersCoexist` (real DB; failed with 23505 before), `TestUserRepository_FindByEmailAndTenantID_BlankEmail`, `TestEmailLookups_BlankEmailMatchesNobody` (both failed before).

Left open: items 1-4 as written (pointer `Email`/`Phone` fields, writing NULL, and a blank-value CHECK). This needs the writers in `authn/service_register.go` and `idp/service_federation.go` (other fixers) and every projection to change together. Until then `''` still means "no email" in storage.

Existing dev DB: recreate it, or run `DROP INDEX uq_users_tenant_email; CREATE UNIQUE INDEX uq_users_tenant_email ON users (tenant_id, email) WHERE deleted_at IS NULL AND email IS NOT NULL AND email <> '';`.

## Fix 2026-11-28 (sweep)
Re-verified on HEAD: blank emails still store `''`; the partial unique index and the blank-lookup guards from the first pass hold. Items 1-4 (pointer `Email`/`Phone`, NULL writes, a blank-value CHECK) were not started in this sweep: they need `authn/service_register.go`, `idp/service_federation.go`, the user package and every users projection (now 9) to change in one commit, plus a backfill of `''` to NULL. Suggested order when done: CHECK `email IS NULL OR email <> ''` last, after every writer uses `ptr.PtrOrNil`.

## Fix 2026-11-28 (sweep 3)
Items 1-4 done (commit `2066cf34`), industry rule: absent email/phone is NULL.
- New GORM serializer `nullempty` (`internal/platform/database/null_if_empty.go`): writes "" as NULL and reads NULL as "". Every users model (user, authn, idp, mfa, iam, client) maps `email`/`phone` with it, so creates and full-row saves can no longer store `''`. Chosen over `*string` on 9 projections: same storage rule, no signature churn across every reader; the Go value stays `string`.
- Map writers: the admin user update writes `ptr.PtrOrNil` for a cleared email/phone (a map bypasses the serializer). The verified email/phone writers always carry a value.
- Migration 029: `chk_users_email_not_blank` / `chk_users_phone_not_blank` (`col IS NULL OR btrim(col) <> ''`); `uq_users_tenant_email` no longer needs `AND email <> ''`.
- Tests: `TestEmaillessUsersCoexist` (runner, real Postgres 17) now creates and full-row-saves two email-less users through `user.User`, checks both are NULL and read back as "", and that `''` is rejected with 23514. Fails without the serializer (23514 on the first create). `TestNullIfEmptySerializer` (unit). `TestIDPUser_EmptyEmailIsInsertedAsNULL` updated to check the bound value is NULL.
- Existing dev DB: `UPDATE users SET email = NULL WHERE btrim(email) = ''; UPDATE users SET phone = NULL WHERE btrim(phone) = ''; ALTER TABLE users ADD CONSTRAINT chk_users_email_not_blank CHECK (email IS NULL OR btrim(email) <> ''), ADD CONSTRAINT chk_users_phone_not_blank CHECK (phone IS NULL OR btrim(phone) <> '');` (or recreate).
