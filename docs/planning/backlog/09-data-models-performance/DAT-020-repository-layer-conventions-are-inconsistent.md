# DAT-020: The repository layer has no single convention — unscoped base CRUD on tenant tables, mixed not-found semantics, a cross-tenant `ListAll`, and stale schema comments

| Field | Value |
|---|---|
| Status | 🟨 Partial |
| Type | Tech debt · Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/database/base_repository.go`, `internal/*/repository_*.go`, `internal/event/service_config.go`, model/migration comments, `internal/platform/runner/migration.go` |

## Summary
`BaseRepository[T]` documents that its finders ignore `tenant_id` (and `UpdateByUUID` / `DeleteByUUID` do too). Every tenant-owned repository embeds it, so tenant isolation depends on each caller remembering a follow-up `if x.TenantID != tenantID` check. Some services use `FindByUUIDAndTenantID`, others `FindByUUID` plus a manual check (see the cross-tenant paths in DAT-001). Not-found handling is mostly `nil, nil` (113 sites), but a few methods return the raw `gorm.ErrRecordNotFound`, so callers cannot rely on one rule. Comments cite migration numbers that no longer exist, which misleads readers in a codebase whose rule is "one create migration per table".

## Evidence
- `platform/database/base_repository.go:72-75`: "WARNING: FindAll, FindByID, and FindByUUID are unscoped — they do not apply tenant_id filtering."
- Cross-tenant `FindAll` on a tenant table: `event/service_config.go:47-51` `ListAll` → `eventTypeRepo.FindAll()` (event_types is per tenant, `074…:14`). There are no callers today, but it is on the service interface (`service_config.go:16`).
- Raw not-found returns: `oauth/repository_signing_key.go:29-35` (`FindByKID`), `branding/repository_branding.go:118-136` (`FindSystemDefault`, `FindSystem`), `user/repository_user_consent.go:47-58`.
- Stale migration references: `iam/model_policy_version_history.go:18` ("082_…"; it is 010), `authn/model_account_link_request.go:16` ("081"; it is 048), `user/model_data_erasure_request.go:14` ("080"; 049), `oauth/model_oauth_dpop_nonce.go:15` ("083"; 072), `oauth/repository_ciba_request.go:77` ("migration 066"; CIBA is 067), `002_create_branding_table.go:54` ("migration 026"), `020_create_client_uris_table.go:43-45` and `038…:32`, `039…:38`, `075…:52` ("024_create_users_table.go"; users is 029), `029_create_users_table.go:87` ("migration 056"; webhooks are 075), `shared/constants.go:120` and `idp/service_saml_slo.go:27` ("migration 046"; sessions are 047).
- `platform/runner/migration.go:113-115`: empty "Block 14/15/16" headings after the last entry; versions 025-027 are unused and 007/013 are deliberate no-ops.
- Several GORM models carry `json:"tenant_id"` tags on internal BIGINT IDs (e.g. `tenant/model_setting.go:16`, `secpolicy/model_setting.go:16`). The response DTOs correctly use UUIDs, so these tags are dead but misleading.

## Impact / failure scenario
A new endpoint calls `repo.FindByUUID(uuid)` and forgets the tenant comparison, creating a cross-tenant IDOR the database cannot prevent (see DAT-001). Callers that expect `nil, nil` treat a raw not-found as a 500.

## Recommended fix
1. Split the base: `GlobalRepository[T]` (unscoped, for global tables only) and `TenantRepository[T]`, whose every method takes `tenantID` and adds `tenant_id = ?`. Tenant tables embed only the latter.
2. Pick one not-found contract (for example `nil, nil` everywhere, or a typed `ErrNotFound`) and enforce it with a lint or shared helper.
3. Remove `ListAll` or scope it by tenant.
4. Fix the comments to reference migration file names, not numbers, and remove the empty registry headings.

## Checklist
| # | Item (file) | Status |
|---|---|---|
| 1 | Tenant-scoped base repository | ⬜ Todo |
| 2 | Not-found contract: `repository_signing_key.go`, `repository_branding.go`, `repository_user_consent.go` | ⬜ Todo |
| 3 | `eventTypeService.ListAll` | ⬜ Todo |
| 4 | Stale migration-number comments (13 sites above) | ⬜ Todo |
| 5 | Registry headings in `runner/migration.go` | ⬜ Todo |
| 6 | Drop `json` tags from GORM models | ⬜ Todo |
| 7 | Sort-column allowlists per table (`SanitizeOrderIn`) already introduced for `service_policies` | 🟨 Partial |
| 8 | Page size capped at 100 in DTO validation and `pagination/query.go:28` | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Each tenant repository method returns nothing for another tenant's UUID | integration | ⬜ Todo |

## Related
DAT-001, DAT-012, DAT-019, TST-013 (tenant isolation IDOR matrix).

## Fix 2026-11-28 (second pass)
Partial, commit `3eb01a24`:
- Item 3: `EventTypeService.ListAll` (cross-tenant `FindAll` over a per-tenant table, no caller) is removed from the interface and the implementation.
- Item 4: all 13 stale references now name the real migration file: `010`, `048`, `049`, `072`, `067`, the `029` users table (was "024"/"026"), `075` webhooks (was "056") and `047` sessions (was "046").
- Item 5: the empty "Block 14/15/16" headings are removed from `runner/migration.go`.
- No test: comments and an unused method only. The event, runner, oauth, idp and shared packages build and pass.
Not changed (decision):
- Item 2: the three raw-not-found methods (`branding.FindSystemDefault`/`FindSystem`, `user_consent.FindLatestByUserAndType`, `oauth.FindByKID`) have callers that test `errors.Is(err, gorm.ErrRecordNotFound)` (`FindActive`, `startup_signing_key.go`). They are correct as written. Switching them to `nil, nil` means changing those callers together; it was not done here.
Left: item 1 (tenant-scoped base repository, a cross-package refactor), item 6 (`json` tags on GORM models, cosmetic).

## Fix 2026-11-28 (sweep)
Re-verified on HEAD. Item 1 (a tenant-scoped base repository) is a cross-package refactor and sits with the architecture work; item 6 (`json` tags on GORM models) is cosmetic. Item 2 stays a decision (callers rely on `gorm.ErrRecordNotFound`). Nothing changed.

## Fix 2026-11-28 (sweep 3)
Not changed in this sweep. Item 1 (a `TenantRepository[T]` base whose every method takes the tenant) is a cross-package signature change of the same size as DAT-012 items 1-2 and should land with it. Item 2 stays a decision: the three raw-not-found methods have callers that branch on `gorm.ErrRecordNotFound`. Item 6 (`json` tags on GORM models) is not cosmetic everywhere: some models (e.g. `branding.Branding`) are serialized by handlers, so each tag needs a per-model check before removal.

## Fix 2026-12-05
Item 6 (owner decision D11): new arch rule `TestModelsCarryNoJSONTags` fails when a GORM model file (`model_*.go`) declares a `json` tag, so models are never serialised and secrets stay out by construction. Cleared in this batch: `internal/client/model_client.go`, `internal/tenant/model_setting.go`, `internal/idp/model_registration_flow_role.go` (each is mapped to a DTO, proto or plain map before encoding; checked handlers, audit snapshots and event payloads, so no response changes). Still allow-listed (may only shrink): branding, event (outbox, event type, event route, tenant event type), federation WIF, invite (`json:"-"` keeps the token digest out of an audit snapshot), notifier email/SMS config, secpolicy (setting, IP rule, settings audit), user (`Password json:"-"`), webhook (endpoint, endpoint event, delivery history). Each needs its audit snapshot / outbox / cache encoding moved to a DTO before its tags can go; the outbox and the json:"-" secret fields are the ones that need care.

**Tests:** `tests/arch` TestModelsCarryNoJSONTags; `internal/client`, `internal/tenant`, `internal/idp` unit suites unchanged and green.

**DB:** none

## Fix 2026-12-05
Item 6 (owner decision D11) is done. The `TestModelsCarryNoJSONTags` allow-list went from 16 files to none (`ratchet(..., nil)`).

**Auth (commits eb4ea861, 52944ad5):**
- Removed every `json` tag from branding, the event models (outbox, event type, event route, tenant event type), federation WIF, invite, notifier email and SMS config, the secpolicy models (setting, IP rule, settings audit), user (`Password`) and the webhook models (endpoint, endpoint event, delivery history).
- A type-checked scan found every place a value of these models (or a struct holding one) flows into an interface, such as `json.Marshal`, audit, cache or respond. Only two encodings turned up:
  - **The invite.send audit snapshot.** It is now `inviteAuditSnapshot` (`invite/types.go`), which keeps the keys the log always recorded (Go field names) and has no field for the token digest. `TestInvite_IsNeverSerialisedIntoAuditPayload` pins the key set. The always-null `RegistrationFlow` key is no longer written.
  - **The account export.** It put the `Profile` and `UserSetting` models (each with a `User` back-reference that carries the password hash) into the response. It now uses `ProfileResponseDTO` and `UserSettingResponseDTO`, so the keys are snake_case, and `schema_version` went from 2 to 3.
- **Outbox:** the model was already mapped to an envelope by `event.OutboxPayload`. The new `TestDeliveryBodyShape` pins the webhook and broker body keys.
- **User:** never JSON-encoded, so there is no shape to keep. Removing `Password json:"-"` is safe because no encoder sees the model.
- No cache entry stores a model.
- Updated the `json:"-"` wording in `docs/features/{registration-and-invites,webhooks,email-and-sms}.md`.

**Tests:** `tests/arch`; unit tests for branding, event, invite, notifier, secpolicy, user, webhook and federation.

**Left:** item 1 (tenant-scoped base repository) and item 2, as before.

**DB:** none
