# IDP-013: JIT provisioning derives the username from the upstream display name with no validation — an `@`-name hijacks a victim's email login, and common names break JIT

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/idp/service_federation.go` (`deriveUsername`, `provisionUser`), `internal/authn/service_login.go` (`findLoginUser`) |
| Standard | OWASP ASVS V2.1 / V5.1 (input validation of identifiers); RFC 8265 (PRECIS username profiles) |

## Summary
A JIT-provisioned user's username is `lower(name)` with spaces replaced by `_`, where `name` is whatever the upstream IdP says (GitHub profile name, Entra display name, SAML `displayName`, Auth0 `name`…). None of the username rules used everywhere else (3–50 chars, `[A-Za-z0-9._-]` only) are applied. The codebase documents precisely why `@` must never appear in a username: password login resolves the **username column first**, so a user named `alice@corp.com` captures Alice's email login. Federation recreates that attack. The same derivation also makes JIT fail for the second person called "John Smith" (unique `(tenant_id, username)`), reported with a misleading "an account with this email already exists" message, and fails with a 500 for names over 255 bytes.

## Evidence
`internal/idp/service_federation.go:2074-2083`
```go
func deriveUsername(meta IdentityMetadata, email string) string {
	if meta.Name != "" {
		return strings.ReplaceAll(strings.ToLower(meta.Name), " ", "_")
	}
	if email != "" {
		parts := strings.SplitN(email, "@", 2)
		return parts[0]
	}
	return "user_" + uuid.New().String()[:8]
}
```
Used verbatim at `service_federation.go:1582-1587`. Duplicate username → `ErrDuplicatedKey` → email re-lookup finds nothing → `NewConflict("an account with this email already exists; sign in with it and link this provider…")` (`:1600-1613`).

Why `@` matters — `internal/authn/validation_register.go:85-95`: "findLoginUser resolves the USERNAME column first … Mallory could register (or rename to) the username "alice@corp.com" … Alice's own email login then resolves to Mallory's row and Alice is locked out of her account permanently."
`internal/authn/service_login.go:142-146`
```go
func findLoginUser(repo UserRepository, usernameOrEmail string, tenantID int64) (*User, error) {
	user, err := repo.FindByUsernameAndTenantID(usernameOrEmail, tenantID)
	if err == nil && user != nil {
		return user, nil
	}
```
Registration and rename enforce the charset (`validation_register.go:99-113`, `internal/user/validation_account.go:29`); federation does not, and neither does admin create/update (`internal/user/validation_user.go:14, 45` — `Length(3, 50)` only), so a `user:create` admin can also name an account `alice@corp.com`.

Attack: attacker with any JIT-enabled upstream account (email `x@attacker.com`, display name `Alice@Corp.com`) signs in once → username `alice@corp.com` → every password login by Alice using her email resolves to the attacker's password-less row and fails (and accrues lockout counters there).

## Impact / failure scenario
- Targeted, persistent denial of password login for any user who signs in by email (admins included) by anyone who can JIT-provision through a social/enterprise IdP.
- Legitimate users with common names cannot be JIT-provisioned; the error tells them to link an account that does not exist.
- Usernames containing arbitrary Unicode/control characters (confusables, RTL overrides) appear in admin UIs and audit logs.

## Root cause
`deriveUsername` predates the username charset rule and was never routed through the shared validator; uniqueness is left to the database with no retry strategy.

## Recommended fix
1. Normalize the candidate: NFKC, lowercase, map to `[a-z0-9._-]`, strip everything else, trim to 50 chars, fallback when shorter than 3. Never derive from `name` if it contains `@`; prefer the email local part or a random handle.
2. On `(tenant_id, username)` conflict, append a short random suffix and retry (bounded) instead of surfacing an email-collision error.
3. Share one `ValidateUsername` helper across `authn`, `user` and `idp` (or a platform package) so every creation path applies the same rule; add a DB `CHECK (username !~ '@')` as a backstop.

## Acceptance criteria
- [ ] No JIT-provisioned username contains `@` or characters outside the shared allow-list, or exceeds 50 chars.
- [ ] Two upstream users with the same display name are both provisioned successfully.
- [ ] Existing usernames containing `@` are reported by a one-off query.

## Tests to add
- `service_federation_test.go` (`deriveUsername` table): `"Alice@Corp.com"`, `"John Smith"`, 300-char name, RTL/zero-width characters, empty name.
- `provisionUser` with username conflict → user created with suffixed username, no Conflict.

## Related
- IDP-026 (case-sensitive email/identifier matching).
- Area 03 (authn) — `findLoginUser` precedence; consider refusing username lookups that contain `@`.

## Re-audit 2026-11-28
Extra case: an upstream with no email (e.g. GitHub user without a verified email) is stored with `email = ''` (idp `User.Email` is a plain string, `internal/idp/deps.go:64`; `service_federation.go:1572-1580`), and `uq_users_tenant_email` only exempts NULL (`internal/platform/database/migration/029_create_users_table.go:58`). The second emailless JIT user hits `ErrDuplicatedKey`; the follow-up `FindByEmailAndTenantID('')` can match the FIRST emailless user and open an account-link request against that stranger's account (`service_federation.go:1594-1611`). Store NULL for an empty email and only treat a duplicate as an email collision when the email index fired.

## Fix 2026-11-28
- `deriveUsername` (`internal/idp/service_federation.go`) now applies the registration rule: it lowercases, keeps only `[a-z0-9._-]` (spaces become `_`), cuts at 50, and needs at least 3 chars. It tries the display name, then the email local part, then `user_<8 hex>`. An `@` can never survive, so an upstream display name like `Alice@Corp.com` can no longer capture Alice's email login.
- `availableUsername` checks `(tenant, username)` before the insert, because a failed insert aborts the transaction. A taken name gets a `_<6 hex>` suffix (5 tries, then a random handle), so two "John Smith"s both provision. Uses the new `idp.UserRepository.FindByUsernameAndTenantID` (adapter in `internal/app/adapters_idp.go`, same `deleted_at IS NULL` scope as `uq_users_tenant_username`).
- Re-audit case: the idp `User.Email` has `gorm:"default:null"`, so an emailless upstream user is inserted with email NULL, not `''`. The duplicate-key fallback no longer runs `FindByEmailAndTenantID('')` when there is no email, so it can no longer route the user to a stranger's account. It returns a plain conflict ("try again").
- Not done: admin create/update (`internal/user/validation_user.go`) still applies only `Length(3, 50)`; the shared-validator and DB `CHECK` backstop from the recommendation were not added. One-off query for existing bad rows: `SELECT tenant_id, user_id, username FROM users WHERE deleted_at IS NULL AND (username LIKE '%@%' OR username !~ '^[A-Za-z0-9._-]{3,50}$');` and `SELECT count(*) FROM users WHERE email = '';` (set those to NULL).
- Tests (`internal/idp/service_federation_jit_test.go`): `TestDeriveUsername_FollowsTheUsernameRule`, `TestAvailableUsername`, `TestFederationServiceProvisionUser_SameDisplayNameIsProvisioned`, `TestFederationServiceProvisionUser_EmaillessDuplicateNeverLooksUpEmptyEmail`, `TestIDPUser_EmptyEmailIsInsertedAsNULL`. All fail with the fix reverted.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (the admin-path rest, branch `worktree-agent-a0cc963cf0d85887d`, commit `5ddbbf22`).**
- `userService.Create` and `Update` (`internal/user/service_user.go`) apply the registration username rule (`validateUsernameCharset`: letters, digits, `. _ -`). This reaches the REST admin path and gRPC `CreateUser`, which skips the DTO. Update checks only when the username changes, so a legacy name does not block other edits.
- Setup `CreateAdminRequestDTO` no longer allows `@`. The console user form regex drops `@`.
- DB backstop: `users.username` carries `chk_users_username_no_at CHECK (position('@' in username) = 0)` (migration 029 in place). The anonymizer now writes the erased username as `deleted_<uuid>` (no `@`; the erased email keeps its placeholder).
**Tests** (fail without the fix): `TestUserService_UsernameRule`, `TestCreateAdminRequestDto_Validate/username_with_@_is_rejected`.
**DB:** before adding the CHECK to an existing DB, rename offending rows (the query from the earlier fix note) and run `UPDATE users SET username = split_part(username, '@', 1) WHERE username LIKE 'deleted\_%@erased';`.

## Note 2026-12-26
- IDP-051 replaced the ban on `@`: an account may use its own email as its username, and sign-in looks for the email first.
