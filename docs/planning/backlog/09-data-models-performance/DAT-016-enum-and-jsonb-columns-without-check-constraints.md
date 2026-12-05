# DAT-016: 14 enum-like columns and ~20 JSONB configuration columns have no CHECK constraint, so any typo or stray direct write is stored and only fails later at read time

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Data integrity · Best practice |
| Severity | Low |
| Confidence | Confirmed (DDL read) |
| Mode | Both |
| Component | migrations 001, 003, 014, 016, 019, 029, 030, 033, 054, 056, 064, 065, 069, 071, 074, 078 |

## Summary
Most status columns are CHECK-constrained, and three JSONB columns validate their shape (`policies.document`, `registration_flows.required_fields`, `workload_identity_federations.attribute_mapping`). The rest do not. The security-critical JSONB configs (`security_settings.*_config`, `tenant_settings.*_config`, client claim mappers) accept any JSON value, including arrays and scalars that the Go decoders turn into silent defaults. DAT-002 shows the opposite failure (code writing values the CHECK rejects). A single source of truth for each vocabulary removes both.

## Evidence
Enum-like, no CHECK: `tenants.status` (001:16), `roles.status` (014:16), `identity_providers.provider` (016:16), `user_identities.provider` (030:21), `user_otps.channel` (033:14), `security_settings_audit.change_type` (056:18), `oauth_consent_challenges.response_type` (064:27), `oauth_par_requests.response_type` (065:17), `oauth_authorize_requests.response_type / screen_hint / code_challenge_method / status` (069:18-24; status is checked at 069:52-56, the others are not), `oauth_token_exchanges.subject_token_type / requested_token_type` (071:12-13), `event_types.category` (074:16), `event_routes.channel` (078:16).
JSONB with no `jsonb_typeof` check: `security_settings.mfa_config … token_config` (054:18-24), `tenant_settings.rate_limit_config / audit_config / maintenance_config` (003:18-20), `clients.config / jwks / scope_claim_mappings / claim_mappers` (019:48, 90, 99, 103), `users.metadata` (029:30), `tenants.metadata` (001:18), `identity_providers.config` (016:25), `profiles.metadata` (035:34), `branding.metadata` (002:32).
Good examples to copy: `008_create_policies_table.go:35-38`, `051_create_registration_flows_table.go:23`, `028_create_workload_identity_federations_table.go:51`.

## Impact / failure scenario
A seeder or provisioning bug writes `"mfa_config": []`. The policy decoder falls back to defaults, and a tenant that required MFA silently stops requiring it. An admin typo such as `status = 'Active'` on a tenant passes the DB and makes every `status = 'active'` gate treat the tenant as inactive.

## Recommended fix
Edit the create migrations in place:
- `CHECK (status IN (…))` for the enum columns, with lists generated from (or tested against) the Go constants (see DAT-002 checklist item 7).
- `CHECK (jsonb_typeof(col) = 'object')` for every JSONB config/metadata column. Where a column holds an array, use `= 'array'` (e.g. `jwks -> 'keys'`).

## Checklist
| # | Item (column group) | Status |
|---|---|---|
| 1 | 14 enum-like columns listed above | ⬜ Todo |
| 2 | `security_settings` 7 JSONB configs | ⬜ Todo |
| 3 | `tenant_settings` 3 JSONB configs | ⬜ Todo |
| 4 | `clients` config / jwks / claim mapping JSONB | ⬜ Todo |
| 5 | metadata JSONB on users, tenants, identity_providers, profiles, branding | ⬜ Todo |
| 6 | Already constrained: clients enums/arrays (019), users.status, invites, sessions, device/CIBA, webhook, auth events, signing keys, policies, WIF | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Insert an array into `security_settings.mfa_config` → 23514 | integration | ⬜ Todo |
| 2 | Constant ↔ CHECK parity unit test (shared with DAT-002) | unit | ⬜ Todo |

## Related
DAT-002, IAM-010 (policy documents parsed leniently).

## Fix 2026-11-28 (second pass)
Partial, commit `1d5e5b03`. Create migrations edited in place:
- `chk_tenants_status` allows `active`, `inactive`, `pending`, `suspended` (the tenant validator plus setup's `pending`). `chk_roles_status` allows `active`, `inactive` (the role validator). `TestCheckConstraintsAcceptWrittenValues` now covers both lists against the `shared.Status*` constants.
- Items 2-3: `jsonb_typeof(col) = 'object'` on the 7 `security_settings` configs and the 3 `tenant_settings` configs. Their writers always marshal a map (`NormalizeSecuritySettingConfig`, `jsonutil.JSONToMap`), and the defaults are objects. Checked on real Postgres: `status = 'Active'` and `mfa_config = '[]'` are now rejected. The runner, tenant and auditlog real-DB tests pass.
Left:
- The 12 other enum-like columns: IdP provider, identity provider, OTP channel, audit change_type, response_type / screen_hint / code_challenge_method, token types, event category, route channel. Each needs its writers traced before a CHECK.
- `clients` config/jwks/claim JSONB and the `metadata` columns. Some writers may store JSON `null` (`json.Marshal` of a nil map), so they need checking before an `= 'object'` rule.
Existing dev DB: recreate it.

## Fix 2026-11-28 (sweep)
Commit `530d1b6d`. Two more enum columns, writers traced first:
- `chk_user_otps_channel`: `sms`, `email` (mfa), `sms_login` (authn SMS login), `email_change`, `phone_verify` (user account). Every `notifier.UserOTP` writer checked.
- `chk_event_routes_channel`: `rabbitmq` (the only value `event/service_management.go` writes; the API does not take a channel).
- Both are pinned in `TestCheckConstraintsAcceptWrittenValues` and were created on a fresh Postgres 17 by the runner test.
- Left: `identity_providers.provider`, `user_identities.provider`, `security_settings_audit.change_type` (written as `update_<section>_config`), the oauth response_type / screen_hint / code_challenge_method columns, token-exchange token types, `event_types.category`; and the clients config/jwks/claim JSONB and `metadata` columns (writers may store JSON `null`).
Existing dev DB: `ALTER TABLE user_otps ADD CONSTRAINT chk_user_otps_channel CHECK (channel IN ('sms','email','sms_login','email_change','phone_verify')); ALTER TABLE event_routes ADD CONSTRAINT chk_event_routes_channel CHECK (channel IN ('rabbitmq'));`

## Fix 2026-11-28 (sweep 3)
Commit `edbc7c95`. Writers traced before each CHECK:
- Enum CHECKs: `chk_identity_providers_provider` and `chk_user_identities_provider` (the 11 `shared.IDPProvider*`), `chk_security_settings_audit_change_type` (`update_<section>_config` × 7), `chk_oauth_consent_challenges_response_type` / `chk_oauth_par_requests_response_type` / `chk_oauth_authorize_requests_response_type` (`code`), `chk_oauth_authorize_requests_screen_hint` (NULL, `signup`, `login`), `chk_oauth_authorize_requests_code_challenge_method` (NULL, `S256`), `chk_oauth_token_exchanges_subject_token_type` / `_requested_token_type` (RFC 8693 access/refresh/id/jwt URIs), `chk_event_types_category` (`event.Category*`).
- Writer fixes: `PrepareAuthorizeSignup` stored `screen_hint = ''` when absent; it now stores NULL. A literal `null` client config passed validation and would be stored as JSON null; it is now a 400 ("config must be a JSON object").
- JSONB: `chk_clients_config_object`, `chk_clients_jwks_object`, `chk_clients_scope_claim_mappings_object`, `chk_clients_claim_mappers_object` (NULL or object; `applyAdvancedConfigToClientColumns` only writes objects), `chk_profiles_metadata_object` (`applyProfileMetadata` always writes an object).
- Proof on Postgres 17: all 16 constraints exist after a fresh migration; `category = 'user'`, `provider = 'Google'` and `config = 'null'` are rejected with 23514. Real-DB tests updated to valid values (`auditlog` and `tenant` retention seeds). The integration tier passes.
Left: `users.metadata`, `tenants.metadata`, `branding.metadata` and `identity_providers.config`. Their request DTOs accept any JSON, including `null` (the IdP config validator explicitly allows it), so each needs a request-level "must be a JSON object" rule before the CHECK, or the CHECK turns a bad request into a 500.
Existing dev DB: recreate it (16 new constraints).
