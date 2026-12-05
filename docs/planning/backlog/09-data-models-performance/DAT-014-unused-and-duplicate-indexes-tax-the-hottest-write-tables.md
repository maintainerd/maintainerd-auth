# DAT-014: ~75 indexes are unused or duplicate other indexes — 12 GIN indexes no query uses (8 of them on the hottest OAuth write tables), ~45 copies of UNIQUE indexes, and 17 empty `deleted_at` partial indexes

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Tech debt |
| Severity | Medium |
| Confidence | Confirmed (static: every index statement parsed from the migrations; a repo-wide search found no `@>`, `<@`, `&&` or `ANY(...)` query on any GIN-indexed column). Confirm the runtime picture with `pg_stat_user_indexes.idx_scan = 0` after a load test |
| Mode | Both |
| Component | `internal/platform/database/migration/*.go` (001-080) |

## Summary
Each extra index costs a write on every INSERT and on every non-HOT UPDATE, plus WAL, vacuum work and cache memory. Several migrations document the right rule. Migration 019 says "No query does array containment on grant_types, so a GIN index here is pure write cost"; 006, 008, 011 and 012 say "No index on uuid: the column is already UNIQUE" and explain why a `deleted_at IS NULL` partial index is useless. But the rule is applied to only five tables. `oauth_refresh_tokens` carries 12 indexes, including two GINs and a duplicate of its UNIQUE `token_hash`.

## Evidence
GIN with no containment query anywhere: `oauth_authorization_codes(scope)` 061:74; `oauth_refresh_tokens(scope)` 062:83 and `(amr)` 062:85; `oauth_consent_grants(scopes)` 063:57; `oauth_consent_challenges(scope)` 064:65; `oauth_par_requests(scope)` 065:55; `oauth_device_codes(scope)` 066:66; `oauth_ciba_requests(scope)` 067:67; `oauth_broker_sessions(app_scope)` 068:106; `oauth_authorize_requests(scope)` 069:75; `tenants(metadata)` 001:34; `management_audit_log(changes)` 057:71. (`policies(document)` 008:64 is documented for "which policies grant action X" but no such query exists yet.)

A plain index duplicating a UNIQUE constraint, examples:
```sql
-- 062: token_hash TEXT NOT NULL UNIQUE, ...
CREATE INDEX IF NOT EXISTS idx_oauth_refresh_token_hash    ON oauth_refresh_tokens (token_hash);
-- 061: code_hash TEXT NOT NULL UNIQUE
CREATE INDEX IF NOT EXISTS idx_oauth_auth_codes_code_hash ON oauth_authorization_codes (code_hash);
-- 068: idp_state TEXT NOT NULL UNIQUE  +  CREATE UNIQUE INDEX uq_oauth_broker_sessions_idp_state ON … (idp_state)
```
The `*_uuid` copies exist on ~40 tables (001:27, 002:58, 003:38, 004:71, 005:59, 009:39, 014:39, 015:46, 016:67, 017:39, 018:39, 021:46, 022:46, 023:56, 029:53, 030:98, 031:46, 032:63, 034:37, 035:82, 042:22, 050:68, 053:91, 054:61, 055:73, 056:56, 058:59, 059:64, 064:63, 065:52, 066:61, 067:62, 068:102, 069:69, 075:71, 076:49, 077:42, 078:44, 079:43, 080:60). Further copies: 038:27 (user_id twice), 039:33 (`credential_key_id`), 066:62 (`user_code`), 048:32-33 and 072:18-19 (partial copies of UNIQUE columns).

Prefix of a full (non-partial) unique key: `role_permissions(role_id)` 015:47, `client_apis(client_id)` 021:47, `client_permissions(client_api_id)` 022:47, `client_roles(client_id)` 024:21, `user_roles(user_id)` 031:47, `user_settings(user_id)` 034:38, `registration_flow_roles(registration_flow_id)` 052:47, `webhook_endpoint_events(webhook_endpoint_id)` 077:43, `event_routes(tenant_id)` 078:45, `tenant_event_types(tenant_id)` 079:44, `event_types(tenant_id)` 074:25, `user_identities(tenant_id)` 030:100, `policy_version_history(policy_id, version_number DESC)` 010:36.

`(deleted_at) WHERE deleted_at IS NULL`: 001:36, 002:61, 004:75, 005:63, 014:44, 016:83, 020:64, 029:61, 035:87, 050:76, 051:81, 053:98, 055:79, 058:64, 059:69, 069:72, 075:75.

## Impact / failure scenario
Each code redemption, refresh rotation, authorize request and PAR write maintains several pointless btree/GIN structures. GIN pending-list flushes add latency spikes on `oauth_refresh_tokens` and `oauth_authorization_codes`. At scale the duplicates also double the memory needed to keep the real lookup indexes hot.

## Recommended fix
Edit the create migrations in place (pre-release policy):
1. Drop the GIN indexes until a containment query exists, and add each back together with that query.
2. Drop plain indexes that duplicate a UNIQUE constraint, and choose one form (constraint or unique index) per key.
3. Drop single-column indexes that are a leading prefix of a non-partial unique index.
4. Drop the `deleted_at IS NULL` partial indexes, and where list queries need it, fold `WHERE deleted_at IS NULL` into the composite indexes instead (as 006/008/011 do).
5. Add a CI check (parse the migrations) that flags a new index which is a prefix of an existing one, or a GIN index with no matching operator in the code.

## Checklist
| # | Item (migration / index group) | Status |
|---|---|---|
| 1 | 12 unused GIN indexes (list above) | ⬜ Todo |
| 2 | ~40 `idx_*_uuid` copies of UNIQUE uuid columns | ⬜ Todo |
| 3 | Hash/code copies: 061:70, 062:78, 066:62, 038:27, 039:33, 048:32, 068:103, 072:18 | ⬜ Todo |
| 4 | 13 prefix-of-unique indexes (list above) | ⬜ Todo |
| 5 | 17 `deleted_at` partial indexes | ⬜ Todo |
| 6 | CI index-hygiene check | ⬜ Todo |
| 7 | Tables already following the rule: services (006), policies (008), apis (011), permissions (012), clients (019), registration flows (051/052), client_uris uuid (020) | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Migration-parsing unit test for duplicate / prefix / unused-GIN indexes | unit | ⬜ Todo |
| 2 | Load test, then assert `idx_scan > 0` for every remaining index on OAuth tables | integration (load) | ⬜ Todo |

## Related
DAT-008, DAT-011, DAT-015, `docs/contributing/database-migrations.md` (post-release CONCURRENTLY rule).

## Fix 2026-11-28 (second pass)
Commit `5db84620`. The list came from the migrated catalog (`pg_index`), not from hand-reading, and every create migration was edited in place.
- Items 1-5: 98 index statements removed:
  - 12 GIN indexes: every one in the ticket's list. `idx_policies_document` is kept, as the ticket notes.
  - 55 non-unique btree indexes that equal, or are a leading prefix of, a non-partial unique index on the same table. This covers the `*_uuid` copies, `code_hash`, `token_hash`, `user_code`, `credential_key_id`, the `tenant_id` indexes covered by DAT-001's `(tenant_id, <pk>)` uniques, `role_permissions(role_id)`, `user_roles(user_id)` and the others in the ticket.
  - The second unique index on `oauth_broker_sessions.idp_state` (`uq_oauth_broker_sessions_idp_state`; the column UNIQUE stays).
  - 17 `(deleted_at) WHERE deleted_at IS NULL` indexes.
  - Orphaned comments in 006, 008 and 011 now say which unique serves the tenant cascade.
- Item 6: `TestIndexHygiene` (runner, real Postgres via `MIGCHECK_DSN`) fails on any prefix/duplicate btree, duplicate unique, GIN or `deleted_at`-only index not in `indexDebt` (which holds only `idx_policies_document`). It also does the DAT-015 FK check. On the old migrations it reports 188 findings; on the new ones, none.
- The 048/072 "partial copies of UNIQUE columns" use different predicates from their uniques, so they serve different queries and were left in place.
Existing dev DB: recreate it (indexes were dropped and added in about 60 create migrations).
