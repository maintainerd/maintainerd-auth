# DAT-002: Code writes values the tables' CHECK constraints reject — the device grant can never issue tokens, deleting a recently active user always fails, "link a provider" can never start, and three more flows break

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Data integrity |
| Severity | High |
| Confidence | Confirmed (traced in code; the CHECK lists are in the migrations; all affected tests use sqlmock or mocks, which never evaluate CHECKs) |
| Mode | Both |
| Component | `oauth_device_codes`, `user_sessions`, `users`, `account_link_requests`, `user_identities`, `oauth_broker_sessions`; `internal/oauth/repository_device_code.go`, `internal/oauth/model_broker_session.go`, `internal/app/adapters_identity_link.go`, `internal/user/service_user.go`, `internal/user/service_account.go`, `internal/authn/repository_account_link_request.go` |

## Summary
Six Go write paths store a value that a CHECK constraint rejects: five enum values missing from the CHECK list, and one empty string where the CHECK requires NULL. Against a real PostgreSQL each one fails with SQLSTATE 23514. The worst three: after a user approves a device code, the token poll always answers `invalid_grant "device code already redeemed"`, so RFC 8628 never completes. Deleting any user who still has an un-revoked session fails, and the whole delete transaction rolls back. Every OAuth-redirect "link a provider to my account" attempt fails at its first INSERT. The CIBA repository already found and documented this exact trap (`repository_ciba_request.go:73-78`), but the device-code repository still uses `consumed`.

## Evidence
Device codes. `oauth/model_device_code.go:18` declares `DeviceCodeStatusConsumed = "consumed"`. `oauth/repository_device_code.go:81-83`:
```go
result := r.DB().Model(&OAuthDeviceCode{}).
    Where("oauth_device_code_id = ? AND status = ?", id, DeviceCodeStatusApproved).
    Update("status", DeviceCodeStatusConsumed)
```
`066_create_oauth_device_codes_table.go:29`: `CHECK (status IN ('pending', 'approved', 'denied', 'expired'))`. `oauth/service_device.go:334-336` turns the error into `invalid_grant "device code already redeemed"`.

User delete. `user/service_user.go:1077`:
```go
"UPDATE user_sessions SET revoked_at = now(), revoked_reason = 'user_deleted' WHERE user_id = ? AND revoked_at IS NULL",
```
`047_create_user_sessions_table.go:34-40`: allowed reasons are `logout, admin_revoke, password_change, password_reset, mfa_change, session_expired, concurrent_limit, suspicious_activity, user_revoke, role_change`. `shared/constants.go:125-134` has no `user_deleted` constant either.

Self-service delete. `user/service_account.go:757` writes `status = 'deleted'`; `029_create_users_table.go:21-24` allows only `active, inactive, pending, suspended`. The anonymization before it has already committed in its own transaction.

Account link. `authn/repository_account_link_request.go:83-85` writes `status = 'used'`; `048_create_account_link_requests_table.go:29` allows `pending, confirmed, rejected, expired`. The caller drops the error (`oauth/service_broker.go:567` `_, _ = …ConsumeConfirmedLink(…)`).

Identity link via redirect. `oauth/model_broker_session.go:34` maps `AppRedirectURI string` (non-pointer). `app/adapters_identity_link.go:27-38` creates a `purpose = 'link'` row without it. GORM DryRun renders `INSERT INTO "oauth_broker_sessions" ("purpose","user_id","app_redirect_uri",…) VALUES ('link',5,'',…)`. `068_create_oauth_broker_sessions_table.go:51-54`:
```sql
CONSTRAINT chk_oauth_broker_sessions_purpose_shape CHECK (
    (purpose = 'link'  AND user_id IS NOT NULL AND app_redirect_uri IS NULL) OR
    (purpose = 'login' AND user_id IS NULL     AND app_redirect_uri IS NOT NULL)
```
`''` is NOT NULL, so `StartIdentityLink` (`idp/service_identity_link.go:126`) always errors.

Admin link. `user/service_user.go:2121` writes `provisioning_source = 'admin_link'`; `030_create_user_identities_table.go:25-29` allows `jit, scim, manual, invite, import`.

## Impact / failure scenario
- Device flow (TVs, CLIs) never completes for any tenant.
- An admin cannot delete a user who has logged in recently (500, nothing changes). Offboarding stalls.
- `DELETE /account` returns 500 *after* anonymizing, so the account stays `active`.
- A confirmed account-link token is never retired, so the single-use guarantee depends only on the broker session.
- Admin "link identity" can never succeed.
- Users can never link a social or enterprise provider to an existing account through the redirect flow (only the raw-token path, IDP-004, works).

## Recommended fix
1. Use values the schema allows, or widen the CHECK in the create migration (edit in place):
   - device: use `expired` as the terminal value, as CIBA does, or add `consumed` to `chk_oauth_device_codes_status`.
   - sessions: add `SessionRevokeUserDeleted = "user_deleted"` to `shared` and to `chk_user_sessions_revoked_reason`.
   - users: use `inactive`, or add `deleted` to `chk_users_status`, and run the status change in the anonymization transaction.
   - account link: add `used` (plus a `used_at` column) to the CHECK.
   - identities: add `admin_link` to the CHECK, or map it to `manual`.
   - broker sessions: make `AppRedirectURI` a `*string` (NULL for link rows), as already done for `AppState` / `AppNonce`.
2. Make every enum a typed Go constant in one place, and add a unit test that parses each migration's `CHECK (col IN (...))` list and asserts that every constant written to that column is in it.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | `oauth_device_codes.status = 'consumed'` — `repository_device_code.go:83` | ⬜ Todo |
| 2 | `user_sessions.revoked_reason = 'user_deleted'` — `service_user.go:1077` | ⬜ Todo |
| 3 | `users.status = 'deleted'` — `service_account.go:757` (tracked in IDP-020, self-service deletion fails after anonymizing) | ⬜ Todo |
| 4 | `account_link_requests.status = 'used'` — `repository_account_link_request.go:85` (error ignored at `service_broker.go:567`) | ⬜ Todo |
| 5 | `user_identities.provisioning_source = 'admin_link'` — `service_user.go:2121` (tracked in IDP-025, admin link identity violates CHECK) | ⬜ Todo |
| 6 | `oauth_broker_sessions.app_redirect_uri = ''` on link rows — `model_broker_session.go:34`, `adapters_identity_link.go:27` | ⬜ Todo |
| 7 | Constants ↔ CHECK-list parity test covering every CHECK-constrained column | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Parse migrations, assert each Go enum constant is accepted by its CHECK | unit | ⬜ Todo |
| 2 | Device flow approve → poll returns tokens on real Postgres | integration | ⬜ Todo |
| 3 | Delete a user with an active session → 200, sessions revoked | integration | ⬜ Todo |
| 4 | `DELETE /account` leaves the user non-active, in one transaction | integration | ⬜ Todo |
| 5 | `StartIdentityLink` inserts a link-purpose broker session on real Postgres | integration | ⬜ Todo |

## Related
- 🔁 Duplicates merged into this ticket (lead review 2026-10-15): [IDP-025](../06-idp-users-privacy/IDP-025-admin-link-identity-violates-check-constraint.md)
IDP-025 (admin link identity violates CHECK), IDP-020 (self-service deletion fails), TST-011 (real integration harness), TST-012, DAT-005 (once item 1 is fixed, the device-approval race in DAT-005 becomes reachable), DAT-017 (the `''`-vs-NULL drift behind item 6).

## Fix 2026-11-28
Widened the CHECKs (migrations 066, 047, 048, 030) for the values the code writes: `oauth_device_codes.status` + `consumed`, `user_sessions.revoked_reason` + `user_deleted`, `account_link_requests.status` + `used`, `user_identities.provisioning_source` + `admin_link`. Items 1, 2, 4, 5 done.

Test: `TestCheckConstraintsAcceptWrittenValues` (migration package, plain unit test) reads each named CHECK from the migration source and asserts every written value, including all `shared.SessionRevoke*` constants. It failed for the four values before the change.

Left open (files owned by other fixers):
- Item 3: `internal/user/service_account.go:766` writes `status = "deleted"`; change it to `"inactive"` (the comment says "Deactivate"). Widening the users CHECK would add a status no filter or DTO knows. The one-transaction part stays with IDP-020.
- Item 6: `internal/oauth/model_broker_session.go:34` `AppRedirectURI string` → `*string` (NULL on link rows), as already done for `AppState`/`AppNonce`.
- Item 7 is covered for the four columns above, not for every CHECK column.

Existing dev DB: recreate it.

## Fix 2026-11-28 (second pass)
- Item 3: already fixed by `72f42393` (AnonymizeUser deactivates; the `status = 'deleted'` write is gone).
- Item 6: `OAuthBrokerSession.AppRedirectURI` is `*string`; login rows write `ptr.PtrOrNil(req.RedirectURI)`, reads use `ptrOrEmpty`. Link rows now insert NULL, as `chk_oauth_broker_sessions_purpose_shape` requires. Commit `1f60846e`. Test `TestBrokerSessionLinkRow_WritesNullAppRedirectURI` (oauth; failed on the old model via `-overlay`).
- Left: item 7 parity covers the four widened columns only, not every CHECK column (see DAT-016).

## Fix 2026-11-28 (sweep)
Item 7 grew by the two DAT-016 constraints (`chk_user_otps_channel`, `chk_event_routes_channel`, commit `530d1b6d`), both now in `TestCheckConstraintsAcceptWrittenValues`. Re-verified on HEAD: items 1-6 stay done. Parity for every older CHECK column (the per-table status lists in 019, 047, 064-080) is still a list-by-list job: each needs its writer constants exported or listed, as done for sessions, tenants and roles.

## Fix 2026-11-28 (sweep 3)
Item 7 done (commit `edbc7c95`). `TestCheckConstraintsAcceptWrittenValues` (migration package) now pins every enum CHECK in the migrations (`col IN (...)`, 64 constraints) to the values its writers use, via Go constants where they exist (`shared.*`, `authevent.*`, `oauth.DeviceCodeStatus*` / `CIBAStatus*` / `BrokerPurpose*` / `ResponseTypeCode`, `event.Category*`) and literal lists naming the owning writer otherwise. New `TestEveryEnumCheckIsPinned` fails when a migration adds an enum CHECK that the table does not cover, or the table pins one no migration declares.
- Proof: with migration 016 reverted to HEAD the pin test fails ("pins chk_identity_providers_provider, which no migration declares"); renaming one entry fails with "has no entry in enumChecks".
- Items 1-6 stay done.
