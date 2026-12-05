# DAT-015: ~85 foreign-key columns (40 operational + 45 audit) have no index whose leading column is that FK, so every cascade or SET NULL from tenants, clients or users scans the child table

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance |
| Severity | Medium |
| Confidence | Confirmed (static: FK and index definitions parsed from all migrations). Runtime cost is Likely; confirm with `EXPLAIN ANALYZE DELETE FROM clients WHERE client_id = …` on seeded data |
| Mode | Both |
| Component | migrations 019-080; operations: tenant purge (`internal/tenant/retention.go`), client hard delete via cascade, user hard delete via tenant purge |

## Summary
PostgreSQL does not index the referencing side of a foreign key. On `DELETE` or `UPDATE` of a parent row, each `ON DELETE CASCADE / SET NULL / RESTRICT` check runs `… WHERE fk = $1` on the child. With no index whose leading column is the FK, that check is a sequential scan of the child, once per deleted parent row. Several FKs on the largest tables are indexed only as the second column of a composite index, or only inside a partial index that excludes the rows the cascade must find (`WHERE revoked_at IS NULL`). The 45 `created_by` / `updated_by → users ON DELETE SET NULL` FKs (23 tables) have no index at all.

## Evidence
Largest tables (FK → no leading index):
- `oauth_refresh_tokens.tenant_id`; `.client_id`. Only `(user_id, client_id)` exists (062:80, 84).
- `oauth_authorization_codes.tenant_id` (061); `oauth_consent_grants.client_id`, `.tenant_id` (063: the only index is `UNIQUE (user_id, client_id)`, :23).
- `oauth_consent_challenges.client_id / user_id / tenant_id` (064); `oauth_par_requests.tenant_id` (065); `oauth_device_codes.tenant_id`, `.user_id` (066); `oauth_ciba_requests.tenant_id` (067); `oauth_broker_sessions.tenant_id / user_id / identity_provider_id` (068); `oauth_authorize_requests.tenant_id` (069); `oauth_dpop_nonces.tenant_id` (072).
- `user_sessions.user_id / tenant_id / client_id` are indexed only `WHERE revoked_at IS NULL` (047:42-51), but a cascade must also reach revoked rows. `identity_provider_id` has no index.
- `user_consents.tenant_id` (045), `account_link_requests.tenant_id / identity_provider_id` (048), `webauthn_challenges.tenant_id` (040), `identity_provider_allowed_audiences.tenant_id` (018), `tenant_event_types.event_type_id` (079), `management_audit_log.actor_client_id` (057), `oauth_token_revocations.revoked_by_user_id / revoked_by_client_id` (070), `oauth_token_exchanges.subject_client_id` (071), `data_erasure_requests.requested_by_*` (049).
- Audit columns `created_by` / `updated_by`: the 13 tables in the 029 loop (`029_create_users_table.go:78-108`), plus profiles, security_settings, ip_restriction_rules, email/sms templates, invites, tenant_members, registration_flows, webhook_endpoints, signing_keys.

## Impact / failure scenario
The tenant purge (DAT-006) deletes a tenant's clients and users in one statement. Each deleted client triggers unindexed scans of `oauth_refresh_tokens`, `oauth_consent_grants`, `oauth_consent_challenges` and `user_sessions` (the revoked rows). Each deleted user triggers up to 45 audit-column SET NULL scans across all tenants' rows. Purging a tenant with 50k users and 20 clients becomes millions of sequential scans in a single transaction, holding locks on shared OAuth tables while it runs.

## Recommended fix
1. Add a leading-column index for every CASCADE/SET NULL FK on the OAuth and session tables. Prefer composites the queries can also use, e.g. `(tenant_id, created_at)` or `(client_id, user_id)`. Edit the create migrations in place.
2. For the audit columns, either add partial indexes `(created_by) WHERE created_by IS NOT NULL`, or change the FK to `ON DELETE NO ACTION`. Users are never hard-deleted outside the tenant purge, where the whole tenant goes anyway.
3. Add a migration-parsing test: every FK column must lead some non-partial index unless allow-listed with a reason.

## Checklist
| # | Item (table.column) | Status |
|---|---|---|
| 1 | `oauth_refresh_tokens.tenant_id`, `.client_id` | ⬜ Todo |
| 2 | `oauth_consent_grants.client_id`, `.tenant_id` | ⬜ Todo |
| 3 | `oauth_authorization_codes / par_requests / device_codes / ciba_requests / authorize_requests / dpop_nonces .tenant_id` | ⬜ Todo |
| 4 | `oauth_consent_challenges.client_id / user_id / tenant_id`; `oauth_broker_sessions.tenant_id / user_id / identity_provider_id` | ⬜ Todo |
| 5 | `user_sessions` non-partial `(user_id)`, `(client_id)`, `(tenant_id)`, `(identity_provider_id)` | ⬜ Todo |
| 6 | `user_consents.tenant_id`, `account_link_requests.tenant_id / identity_provider_id`, `webauthn_challenges.tenant_id`, `identity_provider_allowed_audiences.tenant_id`, `tenant_event_types.event_type_id` | ⬜ Todo |
| 7 | `management_audit_log.actor_client_id`, `oauth_token_revocations.revoked_by_*`, `oauth_token_exchanges.subject_client_id`, `data_erasure_requests.requested_by_*` | ⬜ Todo |
| 8 | 45 `created_by` / `updated_by` audit FKs (23 tables) | ⬜ Todo |
| 9 | FK-index coverage test | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Migration-parsing FK coverage test | unit | ⬜ Todo |
| 2 | Purge a seeded tenant (10k users, 10 clients, 100k refresh tokens) within a time budget | integration (load) | ⬜ Todo |

## Related
DAT-006, DAT-014.

## Fix 2026-11-28 (second pass)
Commit `5db84620`. Every foreign key now leads a usable index. For a DAT-001 `(tenant_id, x)` key that means an index leading with the selective `x`; for a nullable column, a partial index `WHERE col IS NOT NULL` is enough, because the cascade predicate `col = $1` implies it. The list came from the migrated catalog.
- Items 1-7: 63 `idx_<table>_<col>_fk` indexes were added in the tables' own create migrations: OAuth codes, refresh tokens, consent grants/challenges, PAR, device, CIBA, broker sessions, authorize requests, DPoP nonces, `user_sessions` (`user_id`, `client_id`, `tenant_id`, `identity_provider_id`, non-partial on revocation), user consents, account link requests, WebAuthn challenges, allowed audiences, email domains, `tenant_event_types.event_type_id`, `management_audit_log.actor_client_id`, revocation and exchange actors, data erasure requesters, signing keys, WIF, and others.
- Item 8: `created_by`/`updated_by` get partial `IS NOT NULL` indexes. The 13 tables in the 029 audit-FK loop get them from the same loop; the rest get them in their own migrations.
- Item 9: `TestIndexHygiene` (see DAT-014) fails on any FK without such an index. It passes now and failed on the old schema.
Not done: the seeded-purge timing test (load tier).
Existing dev DB: recreate it.
