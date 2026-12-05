# DAT-013: Updates read a row, change one field, then `Save()` every column with no row lock or version check — concurrent edits to different settings silently revert each other (e.g. an MFA requirement switched back off)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Data integrity · Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code; under READ COMMITTED the second `Save` writes the stale copy of every column it did not touch) |
| Mode | Both |
| Component | `internal/platform/database/base_repository.go` (`CreateOrUpdate` = `Save`); `internal/secpolicy/service_setting.go`, `internal/tenant/service_setting.go`, `internal/branding/service_branding.go`, `internal/iam/service_role.go`, `internal/idp/service_provider.go`, `internal/client/service_client.go` and ~40 other sites |

## Summary
`BaseRepository.CreateOrUpdate` is `Omit(clause.Associations).Save(entity)`, which writes every column of the struct. Services use it as "read row → mutate one field → save" without `SELECT … FOR UPDATE`, an optimistic version predicate, or a column-targeted `Updates`. `security_settings` holds seven independent JSONB policies in one row, and each console form saves one of them. Two admins (or the ecosystem provisioner) editing different sections at the same time lose one edit. The table even has a `version` column, but it is only incremented after the save and never compared.

## Evidence
`platform/database/base_repository.go:120-125`:
```go
func (r *BaseRepository[T]) CreateOrUpdate(entity *T) (*T, error) {
    if err := r.db.Omit(clause.Associations).Save(entity).Error; err != nil {
```
`secpolicy/service_setting.go:293` reads with a plain `FindByTenantID`, `:313-323` replaces one JSONB column, `:331` `CreateOrUpdate(setting)` saves all seven, `:338` then `IncrementVersion` (`repository_setting.go:85-89`, `version + 1`, no predicate).
`tenant/service_setting.go:170-192`: merges into one of `rate_limit_config` / `audit_config` / `maintenance_config`, then `CreateOrUpdate(setting)` writes all three.
Lock usage across the repo: only `authn/repository_user_lockout.go`, `invite/repository_invite.go` and `event/repository_outbox.go` use `FOR UPDATE`. There are 45 `CreateOrUpdate` call sites in services.

## Impact / failure scenario
Admin A enables "require MFA" (`mfa_config`) while admin B saves a password-length change (`password_config`). Both read version 7. A commits, then B's `Save` writes B's stale `mfa_config`, and MFA enforcement is off again. Both admins saw success, and the audit table records two changes as if both stood. The same pattern loses concurrent edits to branding tokens, role or IdP fields, and tenant maintenance or audit configuration.

## Recommended fix
1. Write only what changed: `Model(&T{}).Where(pk).Updates(map[string]any{"mfa_config": …, "updated_by": …})`.
2. Where a read-modify-write is unavoidable (JSONB merge), lock the row (`clause.Locking{Strength: "UPDATE"}`) or use optimistic concurrency: `UPDATE … SET …, version = version + 1 WHERE id = ? AND version = ?`, and return 409 on 0 rows. Expose `version` / ETag to the console.
3. Retire `CreateOrUpdate` for updates. Keep `Save` only for create-or-replace of rows the caller fully owns.

## Checklist
| # | Item (file / table) | Status |
|---|---|---|
| 1 | `security_settings` section updates — `secpolicy/service_setting.go:285-340` | ⬜ Todo |
| 2 | `tenant_settings` section updates — `tenant/service_setting.go:160-195` | ⬜ Todo |
| 3 | `branding` — `branding/service_branding.go:220,252,293,391,484` | ⬜ Todo |
| 4 | `roles` — `iam/service_role.go:478,578` | ⬜ Todo |
| 5 | `identity_providers` — `idp/service_provider.go:490` | ⬜ Todo |
| 6 | `clients` (7 sites, `client/service_client.go`) — tracked in TEN-015 | ⬜ Todo |
| 7 | `apis`, `permissions`, `services`, `registration_flows`, `tenant_members`, `email_config`, `sms_config`, `profiles` (remaining sites) | ⬜ Todo |
| 8 | Lockout, invite and outbox paths already lock rows | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Concurrent `UpdateMFAConfig` and `UpdatePasswordConfig` → both changes persist (or the second gets 409) | integration | ⬜ Todo |
| 2 | Stale `version` on update → 409 | integration | ⬜ Todo |

## Related
TEN-015 (client update overwrites concurrent writes), DAT-020.

## Fix 2026-11-28 (second pass)
Item 1 done (commit `a9ce3920`). `SecuritySettingRepository.LockByTenantID` runs `SELECT 1 FROM security_settings WHERE tenant_id = ? FOR UPDATE` as the first statement of `updateConfig`'s transaction, before `FindByTenantID`. Under READ COMMITTED the read that follows the lock sees the latest committed row, so the full-row save no longer writes a stale copy of the other six sections. Concurrent section saves queue on the row lock instead of reverting each other. The audit row and `IncrementVersion` are unchanged.
Tests: `TestSecuritySettingService_UpdateConfig_LocksBeforeRead` (lock before find; failed on the old code) and `TestSecuritySettingRepository_LockByTenantID` (SQL). The secpolicy, authn and mfa mocks gained `LockByTenantID`.
Left:
- Item 2, `tenant_settings` (`internal/tenant`, other fixer). Suggested fix: `UPDATE tenant_settings SET <col> = <col> || ?::jsonb` is the same shallow merge done atomically.
- Items 3-7: branding, roles, IdPs, clients (TEN-015) and the remaining `CreateOrUpdate` sites.
- Exposing `version`/ETag to the console.

## Fix 2026-11-28 (sweep)
Commit `c178928e`. Item 5: `IdentityProviderService.Update` calls the new `IdentityProviderRepository.LockByUUID` (`SELECT 1 FROM identity_providers WHERE identity_provider_uuid = ? FOR UPDATE`) as the first statement of its transaction, before the full read it saves back with `CreateOrUpdate`. Same pattern as `security_settings` (item 1): concurrent edits queue on the row lock and the read after it sees the latest committed row.
- Tests: `TestIdentityProviderService_Update_LocksBeforeRead` (lock, then find; fails on the old code with only "find") and `TestIdentityProviderRepository_LockByUUID` (SQL; the statement was also run on Postgres 17). idp package passes.
- Not done and why: item 2 (`internal/tenant`, tenancy fixer); item 4 roles (`internal/iam`, IAM fixer); item 6 clients (TEN-015). Item 3 branding: `brandingService.Update` runs no transaction and saves the whole row it read, so a concurrent `SetLogoData` can be overwritten with the stale logo; the right fix is a column-scoped update (`Select` of the edited columns) rather than a lock. Item 7 and the console ETag are not started.

## Fix 2026-11-28 (sweep 3)
Commits `433e3eeb`, `27354c70`. Industry rule applied: write only what changed; lock only where a read-modify-write is unavoidable.
- Item 2 `tenant_settings`: `TenantSettingRepository.MergeConfig` merges the posted keys in one statement (`UPDATE … SET col = col || ?::jsonb … RETURNING *`, column from a fixed allow-list). Same shallow merge as before, now atomic; no read-modify-Save.
- Item 3 branding: `Update`, `UpdateByUUID`, `Activate`, `RestoreSystem`, `SetLogoData` write only their columns via `UpdateByID` (`brandingEditColumns`); a logo upload or activation is no longer reverted by a stale theme save.
- Item 4 roles: `Update` and `SetStatusByUUID` write only name/description/status (status).
- Item 6 clients: already locked (`FindByUUIDAndTenantIDForUpdate` on update, rotate and status, TEN-015).
- Item 7: API, service, permission, IdP and registration-flow status setters write only `status` (plus `updated_by`); tenant `Update` writes only name/display_name/description (it used to write back the status it read, so a concurrent suspension could be undone).
- Tests: `TestTenantSettingMergeConfig_ConcurrentSections_RealDB` (Postgres 17: 40 concurrent merges across two sections, all keys survive), `TestTenantSettingService_UpdateConfigSections`, `TestRoleService_Update/writes_only_the_edited_columns`, `TestBrandingService_Update/writes_only_the_edited_columns`, `TestRegistrationFlowService_SetStatus/success_sets_the_status_and_stamps_the_actor`, `TestTenantService_Update/writes_only_name,_display_name_and_description`, and the status-only assertions in the permission, service and IdP SetStatus error tests. The role, branding, registration-flow, tenant-update and tenant-settings tests fail on HEAD via `-overlay` (checked).
- Not changed, on purpose: client URI and IdP-connection edits (each form writes every editable column of its row), email/SMS config (single-form rows), the console `version`/ETag (no lost-update case left that needs it).
