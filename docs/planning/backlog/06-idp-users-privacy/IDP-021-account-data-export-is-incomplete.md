# IDP-021: Self-service data export (`GET /account/export`) omits most personal data categories (identities, sessions/IPs, consents, devices, MFA enrolments, events, extra profiles)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_account.go` (`ExportAccountData`), `internal/user/types.go` (`AccountExportDTO`) |
| Standard | GDPR Art. 15 (right of access: all personal data + processing info), Art. 20 (portability) |

## Summary
The export returns only `user_uuid`, username, email, phone, `created_at`, role names, one profile and settings. Everything else the system stores about the subject — linked external identities (upstream subject, email, name, picture), sessions with IP/user-agent history, consent records, trusted devices, enrolled MFA methods (phone numbers, email factors, WebAuthn names), authentication events, account-link requests, verification timestamps, `metadata`/`external_id`/`last_login_at`, additional profiles and the avatar — is absent. The feature is advertised as "data export" in the plan.

## Evidence
`internal/user/service_account.go:770-795`
```go
user, err := s.userRepo.FindByID(userID, "Roles", "Profile", "UserSetting")
...
export := &AccountExportDTO{
	UserUUID:  user.UserUUID.String(),
	Username:  user.Username,
	Email:     user.Email,
	Phone:     user.Phone,
	CreatedAt: user.CreatedAt,
	Roles:     roleNames,
}
if user.Profile != nil { export.Profile = user.Profile }
if user.UserSetting != nil { export.Settings = user.UserSetting }
```
`Profile` is a has-one association (`model_user.go:49`), so only one of possibly many profiles is exported. `plan/auth/README.md` — "End-user account console — … data export, erasure" marked done.
Done well: secrets are excluded (`Password json:"-"`, no MFA secrets), and the endpoint is self-only behind `account:user:read:self`.

## Impact / failure scenario
Incomplete responses to subject-access requests (regulatory exposure for every tenant relying on the built-in export); users cannot see which external identities, devices or sessions are attached to their account.

## Root cause
Export assembled from the `users` row and a few preloads rather than from an inventory of personal-data stores.

## Recommended fix
Build the export from the same PII inventory as erasure (IDP-019): include identities (provider, issuer, sub, metadata), all profiles + avatar (base64 or link), sessions (created/last-seen, IP, UA, client), consents (type, version, accepted, timestamp), trusted devices, MFA enrolments (type, masked target, created), recent auth events (bounded window), account-link requests, verification timestamps and `metadata`. Exclude secrets explicitly. Offer a machine-readable JSON schema version.

## Acceptance criteria
- [ ] Export contains every category listed above, and no secret material.
- [ ] A test fails if a new PII table is added without being exported or explicitly excluded.

## Tests to add
- `service_account_test.go`: export includes identities, consents, sessions, devices, MFA enrolments, all profiles.
- Negative test: no password hash / TOTP secret / backup codes / refresh credentials in output.

## Related
- IDP-019 (erasure inventory), IDP-031 (consent ledger).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `c68ffcd0`).** `ExportAccountData` (`internal/user/service_account.go`) now returns `schema_version`, the verification flags and timestamps, `metadata`, `external_id`, `last_login_at`, and a `records` map read from one inventory (`accountExportSources`): identities, all profiles (including soft-deleted), sessions with IP/UA, consents, trusted devices, MFA enrolments (TOTP, WebAuthn names, MFA phones and emails), account-link requests, OAuth consent grants and the latest auth events (1000 rows per category, newest first). Only non-secret columns are selected.
**Tests:** `TestAccountService_ExportAccountData_AllCategoriesNoSecrets` (every category present; no column names a password, secret, public key, token, hash, code or `provider_claims`). It fails to build without the fix.
**Left open.** The profile picture (binary, would need a link or base64) and a test that fails when a new PII table is added without being exported or excluded.

## Fix 2026-11-28 (sweep 4)
- New `TestAccountExport_InventoryCoversEveryUserTable`: it scans every create migration for tables with a `*user_id BIGINT` column and fails unless the table is exported (`accountExportSources`, plus `users`/`user_settings`) or listed in `accountExportExclusions` with a reason. Checked that removing one exclusion fails it.
- Avatar decision (Auth0/Keycloak parity): the export carries the picture as `profiles.profile_url`, the URL the image is served at, not the bytes.
