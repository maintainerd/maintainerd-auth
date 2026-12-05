# DAT-017: ~35 nullable columns are mapped to non-pointer Go fields (and a few NOT NULL columns to pointers), so "absent" is stored as `''` or `0` in some paths and NULL in others

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt · Data integrity |
| Severity | Low |
| Confidence | Confirmed (static comparison of every canonical `model_*.go` against its CREATE TABLE; the parser's false positives from CHECK lines were removed by hand) |
| Mode | Both |
| Component | canonical models in `internal/{branding,notifier,tenant,iam,event,oauth,secpolicy,user,webhook}/model_*.go`; migrations 001-080 |

## Summary
Where a column is nullable but the Go field is `string`/`int`, GORM writes the zero value (`''`, `0`) on insert and on full-row saves, while seeders, raw SQL and partial `Updates` leave NULL. The column then has two encodings of "not set", so `IS NULL` filters, `COALESCE`, uniqueness and CHECK constraints behave differently by write path. Two instances are real bugs and have their own tickets: `users.email` / `users.phone` (DAT-007) and `oauth_broker_sessions.app_redirect_uri` (DAT-002 item 6). The rest are latent. Migration comments in 006/008/011/051 show the team already prefers `NOT NULL DEFAULT ''` when the model is non-pointer; this ticket applies that rule everywhere.

## Evidence
Nullable column ↔ non-pointer field (model file):
- `branding`: name, company_name, logo_url, logo_content_type, favicon_url, support_url, privacy_policy_url, terms_of_service_url (`branding/model_branding.go:15-23`; 002:23-31).
- `email_config`: host, port, username, the encrypted credential column, from_name, reply_to, logo_url (`notifier/model_email_config.go`; 004:18-26).
- `sms_config`: account_sid, the encrypted auth column, from_number, sender_id (`notifier/model_sms_config.go`; 005:17-20).
- `tenants.display_name`, `tenants.description` (`tenant/model_tenant.go:15-16`; 001:14-15).
- `roles.description` (`iam/model_role.go`; 014:15). `identity_providers.identifier` (`idp/model_provider.go:20`; 016:18, globally unique when present).
- `event_types.description` (074:17). `integration_event_outbox.subject_type / trace_id / request_id` (`event/model_outbox.go`; 080:21, 25-26).
- `oauth_device_codes.auth_acr`, `oauth_ciba_requests.auth_acr` (066:20, 067:21).
- `ip_restriction_rules.description` (055:19). `webhook_endpoints.description` and its encrypted signing column; `webhook_delivery_history.response_summary / error_reason` (075/076).
- `security_settings_audit.ip_address INET` ↔ `IPAddress string` (`secpolicy/model_settings_audit.go:21`). An empty string is not a valid `inet`, so an audit write with no client IP would fail the settings update (Likely: confirm by calling `UpdateMFAConfig` with `ipAddress = ""`).

NOT NULL column ↔ pointer field: `policies.description` (`*string`, `iam/model_policy.go:16`; 008:18 `NOT NULL DEFAULT ''`); `user_tokens.updated_at` (`*time.Time`, `user/model_user_token.go`); `workload_identity_federations.is_active` and `clients.allow_registration / allow_magic_link / require_consent / require_pkce`, `client_identity_providers.enabled` (`*bool` with defaults — intentional tri-state, documented in `client/model_client.go:90-118`).

## Impact / failure scenario
Branding fallback logic that checks `logo_url IS NULL` misses rows saved by the console with `''`. An IdP saved without an identifier through a future path would occupy the single global `''` slot of `uq_identity_providers_identifier`. Analysts querying outbox rows by `trace_id IS NULL` get wrong answers. None of these is exploitable today, but each is a trap for the next feature.

## Recommended fix
For each column choose one rule and apply it in both places (edit the create migration in place):
- "Absent is meaningful" → pointer field + nullable column + `CHECK (col IS NULL OR btrim(col) <> '')`.
- "Absent = empty" → non-pointer field + `NOT NULL DEFAULT ''` (the 006/008/011 pattern).
Add a unit test that parses the migrations and fails on nullable ↔ non-pointer pairs not on an explicit allow-list.

## Checklist
| # | Item (table / columns) | Status |
|---|---|---|
| 1 | `users.email` / `phone` — DAT-007 | ⬜ Todo |
| 2 | `oauth_broker_sessions.app_redirect_uri` — DAT-002 item 6 | ⬜ Todo |
| 3 | `branding` 8 columns | ⬜ Todo |
| 4 | `email_config` 7 columns, `sms_config` 4 columns | ⬜ Todo |
| 5 | `tenants`, `roles`, `event_types`, `ip_restriction_rules`, `webhook_endpoints` descriptions | ⬜ Todo |
| 6 | `identity_providers.identifier` | ⬜ Todo |
| 7 | `integration_event_outbox` subject_type / trace_id / request_id; device/CIBA `auth_acr`; webhook delivery text columns | ⬜ Todo |
| 8 | `security_settings_audit.ip_address` (INET) / `user_agent` → pointers | ⬜ Todo |
| 9 | `policies.description` pointer vs NOT NULL | ⬜ Todo |
| 10 | Tables already aligned with `NOT NULL DEFAULT ''`: services, policies, apis, permissions, registration_flows | ✅ Done |
| 11 | Parity test | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Migration ↔ model nullability parity test | unit | ⬜ Todo |
| 2 | Security-settings update with empty client IP succeeds and stores NULL | integration | ⬜ Todo |

## Related
DAT-002, DAT-007, DAT-019.

## Fix 2026-11-28 (second pass)
Partial, commit `ddbd05f1`.
- Item 8: confirmed against real Postgres (`SELECT ''::inet` fails with "invalid input syntax for type inet"). `SecuritySettingsAudit.IPAddress` and `.UserAgent` are now `*string`, and `updateConfig` writes `ptr.PtrOrNil(...)`, so a settings update with no client IP is no longer rolled back by its audit insert. Test `TestSecuritySettingService_UpdateConfig_AuditStoresNullForMissingClientInfo` (did not build before: string fields).
- Item 2: done in DAT-002 (`AppRedirectURI` is `*string`).
Left: items 1 (DAT-007), 3-7, 9-11 (branding, email/sms config, descriptions, IdP identifier, outbox and delivery text columns, `policies.description`, parity test). Each column needs a chosen rule, and its writers and readers must change together.

## Fix 2026-11-28 (sweep)
Re-verified on HEAD: items 2 and 8 stay done; items 1 (DAT-007), 3-7, 9-11 not changed in this sweep. Each column needs a rule (pointer + NULL, or `NOT NULL DEFAULT ''` with a non-pointer field) and its writers and readers changed together; branding, email/sms config and IdP identifier are the next candidates.

## Fix 2026-11-28 (sweep 3)
Commits `2066cf34` (item 1), `45bdc3e9` (items 3-9, 11). One rule per column, applied in the migration and the model:
- "Absent = empty" → `NOT NULL DEFAULT ''` (the models are non-pointer strings, and no writer stores NULL): branding name, company_name, logo_url, logo_content_type, favicon_url, support_url, privacy_policy_url, terms_of_service_url; email_config host, username, password_encrypted, from_name, reply_to, logo_url; sms_config account_sid, auth_token_encrypted, from_number, sender_id; tenants display_name, description; roles.description; event_types.description; integration_event_outbox subject_type, trace_id, request_id; ip_restriction_rules.description; webhook_endpoints secret_encrypted, description; webhook_delivery_history response_summary, error_reason.
- "Absent is meaningful" → NULL via the `nullempty` serializer: `identity_providers.identifier` on all six projections (globally unique when present; plus `chk_identity_providers_identifier_not_blank`), device and CIBA `auth_acr` (model tags only; migrations 066/067 untouched; the device approval map writes `PtrOrNil`), users email/phone (DAT-007).
- Item 9 `policies.description` and the other NOT NULL ↔ pointer pairs are intentional and documented in the test's allow-list: tri-state create flags (client allow_registration / allow_magic_link / require_consent / require_pkce, client_identity_providers.enabled, WIF is_active), `user_tokens.updated_at` (autoUpdateTime), `policies.description` (`default:''`, nil leaves it unchanged on Updates).
- Item 11: `TestProjectionNullabilityMatchesSchema` (runner, real Postgres) maps all 133 `TableName()` structs against `information_schema` and fails on a nullable column mapped to a non-pointer string without `serializer:nullempty`, or a NOT NULL column mapped to a pointer, outside the allow-list. It reported 74 mismatches before; 0 now.
- Existing dev DB: recreate it (ALTERs: `UPDATE <t> SET <c> = '' WHERE <c> IS NULL; ALTER TABLE <t> ALTER COLUMN <c> SET DEFAULT '', ALTER COLUMN <c> SET NOT NULL;` for each column above; `UPDATE identity_providers SET identifier = NULL WHERE btrim(identifier) = ''; ALTER TABLE identity_providers ADD CONSTRAINT chk_identity_providers_identifier_not_blank CHECK (identifier IS NULL OR btrim(identifier) <> '');`).
