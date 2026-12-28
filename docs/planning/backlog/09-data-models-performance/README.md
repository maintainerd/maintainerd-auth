# Area 09 — Data models, relationships, schema & query performance

**Status legend:** `⬜ Todo` · `🟨 Partial` · `✅ Done`

## Health overview
The schema has a strong base:
- **Keys and types.** Every table uses a BIGSERIAL internal key with a UUID public id, and no internal key reaches an API DTO or the webhook/broker payload. All timestamps are `TIMESTAMPTZ` and durations are consistently in seconds.
- **Constraints.** Most unique keys on soft-delete tables are partial (`WHERE deleted_at IS NULL`). Many invariants are enforced in DDL: client auth/PKCE rules, broker-session purpose shape, policy document shape, the MFA flag triggers, and the auth-event and audit immutability triggers.
- **Patterns to copy.** The best single-use paths (auth codes, PAR, DPoP, TOTP step, broker sessions, invites, lockouts, outbox claim) are textbook. `auth_events` is partitioned and keyset-paged.

The weak spots are where the database stops enforcing what the services assume:
- **Tenant isolation lives only in application code.** No foreign key is tenant-consistent, and two live paths already write cross-tenant identities (DAT-001).
- **Bugs that sqlmock tests cannot catch.** Several CHECK constraints reject values the code writes, and a delete filters on a column that does not exist (DAT-002, DAT-003).
- **Soft delete leaks.** Soft-deleted rows come back through 33 projection structs, including deleted redirect URIs (DAT-004).
- **Retention and growth.** Retention, cleanup and index hygiene do not scale: an unbatched cleanup, a tenant purge blocked by immutable tables, 75 unused or duplicate indexes, and unindexed foreign keys (DAT-006, DAT-008, DAT-014, DAT-015).

Nearly every High here would have been caught by one real-Postgres integration run, so the TST-011 / TST-012 harness is the force multiplier.

Duplicates deliberately not re-ticketed:
- PLT-016 / AUN-005: case-sensitive email/username uniqueness
- AUN-010: OTP double spend
- PLT-009 / PLT-023: audit partitions
- IAM-003: permission-name uniqueness after the in-flight migration 012 change
- AUN-014: trusted device not keyed by tenant
- OAU-016: refresh rotation race
- PLT-015: webhook retry claim
- TEN-015: client lost update

These are referenced from the relevant tickets and from `MODEL-CATALOG.md`.

### Re-audit 2026-11-28
A blind re-audit of every migration, all 133 GORM projections (script-checked against the DDL), repositories, retention and cache found 16 issues. 15 were already ticketed here or in other areas: TEN-011, IAM-003, DAT-002/IDP-025, AUN-009, PLT-016/AUN-005, DAT-019, DAT-004, DAT-006, PLT-009, PLT-023, DAT-014, DAT-008/DAT-010 and OAU-011. One new ticket: DAT-021 (N+1 counts on the service list). Updated tickets: DAT-006 (audit-table `SET NULL` cascades are a likely extra purge blocker), DAT-018 (code facts confirmed), DAT-019 (exact list of phantom projection columns) and IAM-003 (provisioning silently skips the product permission; existing DBs keep the old unique index). From this area, the main cause of the external-host "token rejected" symptom is OAU-011: refresh tokens do not store the audience, so refreshed tokens fall back to `aud = client_id`.

### Scale review 2026-12-09 (10M users)
A review of the schema and hot paths for 10M users found the structure sound: tenant-consistent foreign keys, BIGINT keys with UUIDv7 public ids, case-insensitive per-tenant uniques, index hygiene enforced by `TestIndexHygiene`, batched purges and a partitioned `auth_events`. Three tables would still hurt at that size: DAT-022 (refresh-token rows kept for 7 days per rotation), DAT-023 (every login rewrites `users` through all its indexes) and DAT-024 (admin search and paging scan the whole tenant). Together with IAM-034 (policy set decoded on every `Authorize`), they are queued after the current wave (owner, 2026-12-09). TST-030 runs first in that wave, to measure each fix at 10M users.

## Tickets
<!-- index:start -->
| Status | ID | Severity | Type | Title | Confidence |
|---|---|---|---|---|---|
| ✅ Done | [DAT-001](DAT-001-schema-allows-rows-to-reference-another-tenants-rows.md) | 🔴 Critical | Security | The schema lets a row in tenant B reference a user, client, role or IdP of tenant A (no tenant-consistent foreign keys), and two live write paths already do it | Confirmed |
| ✅ Done | [DAT-002](DAT-002-code-writes-status-values-the-check-constraints-reject.md) | 🟠 High | Bug | Code writes values the tables' CHECK constraints reject — the device grant can never issue tokens, deleting a recently active user always fails, "link a provider" can never start, and three more flows break | Confirmed |
| ✅ Done | [DAT-003](DAT-003-client-delete-filters-client-permissions-on-a-missing-column.md) | 🟠 High | Bug | Deleting any OAuth client fails with a 500 — the child cleanup filters `client_permissions` on a `client_id` column that table does not have | Confirmed |
| ✅ Done | [DAT-004](DAT-004-soft-deleted-rows-leak-through-projections-and-raw-queries.md) | 🟠 High | Security | Soft-deleted rows leak back into live flows — 33 projection structs omit `DeletedAt`, so a redirect URI an admin deleted is still accepted at `/oauth/authorize`, PAR and logout | Confirmed |
| ✅ Done | [DAT-005](DAT-005-one-time-rows-consumed-with-unguarded-read-then-write.md) | 🟠 High | Security | One-time rows (reset/magic links, recovery codes, device/CIBA approvals, consent challenges) are consumed with an unguarded read-then-write, so concurrent requests can spend them twice | Confirmed |
| ✅ Done | [DAT-006](DAT-006-tenant-purge-blocked-by-immutable-history-tables.md) | 🟠 High | Bug | The tenant retention purge can never delete a tenant that has policy history or token-exchange rows, and one such tenant blocks the purge of every other tenant | Confirmed |
| ✅ Done | [DAT-007](DAT-007-missing-email-stored-as-empty-string-blocks-second-user.md) | 🟠 High | Bug | A missing email is stored as `''` instead of NULL, so each tenant can hold only one email-less user — the next username-only signup or email-less federated login fails or is routed to a stranger's account | Confirmed |
| ✅ Done | [DAT-008](DAT-008-cleanup-runner-never-batches-and-never-purges-soft-delete-tables.md) | 🟠 High | Performance | The ephemeral-row cleanup never batches (GORM drops `LIMIT` on Postgres DELETE), and for soft-delete models it only sets `deleted_at` — `oauth_authorize_requests` grows by one row per `/authorize` forever | Confirmed |
| ✅ Done | [DAT-009](DAT-009-cached-user-context-survives-privilege-and-account-changes.md) | 🟠 High | Security | The Redis user-context cache (10 min) is not invalidated on ownership transfer, API/service deletion, erasure or contact changes; one tenant's client edit flushes every tenant; and the event write gate can stay stale forever | Confirmed |
| ✅ Done | [DAT-022](DAT-022-refresh-token-table-keeps-every-rotated-token-for-seven-days.md) | 🟠 High | Performance | The refresh-token table keeps every rotated token for 7 days, so at 10M users it holds hundreds of millions of rows | Confirmed |
| ✅ Done | [DAT-025](DAT-025-auth-event-list-counts-every-event-of-the-tenant.md) | 🟠 High | Performance | The admin auth-event list counts every event of the tenant on each call: seconds at 5M events | Confirmed |
| ✅ Done | [DAT-030](DAT-030-every-auth-event-is-stored-with-id-zero.md) | 🟠 High | Bug | Every auth event is stored with id 0, so cursor paging stops after one page and colliding events are lost | Confirmed |
| ✅ Done | [DAT-031](DAT-031-sign-in-log-names-nobody.md) | 🟠 High | Bug | The sign-in log did not say who signed in, and its CSV could run formulas | Confirmed |
| ✅ Done | [DAT-010](DAT-010-append-only-and-attempt-tables-have-no-retention.md) | 🟡 Medium | Performance | Seven tables grow without bound — audit/history tables have no retention job, and `user_lockouts` / `account_link_requests` keep one row per attacker-chosen identifier or link attempt forever | Confirmed |
| ✅ Done | [DAT-011](DAT-011-hot-path-writes-and-list-queries-scale-with-table-size.md) | 🟡 Medium | Performance | Query cost grows with table size on hot and public paths — a session write on every request, an uncached PDP, `/setup/status` loading every tenant, full-history audit scans, and keyset pages that skip rows when sorted | Confirmed |
| ✅ Done | [DAT-012](DAT-012-repositories-drop-the-request-context.md) | 🟡 Medium | Best practice | The data layer drops the request context — 459 of 464 repository methods and ~100 transactions run without `ctx`, so cancelled requests keep their DB work and DB spans are detached from the request trace | Confirmed |
| ✅ Done | [DAT-013](DAT-013-full-row-saves-without-lock-or-version-lose-concurrent-edits.md) | 🟡 Medium | Data integrity | Updates read a row, change one field, then `Save()` every column with no row lock or version check — concurrent edits to different settings silently revert each other (e.g. an MFA requirement switched back off) | Confirmed |
| ✅ Done | [DAT-014](DAT-014-unused-and-duplicate-indexes-tax-the-hottest-write-tables.md) | 🟡 Medium | Performance | ~75 indexes are unused or duplicate other indexes — 12 GIN indexes no query uses (8 of them on the hottest OAuth write tables), ~45 copies of UNIQUE indexes, and 17 empty `deleted_at` partial indexes | Confirmed |
| ✅ Done | [DAT-015](DAT-015-foreign-keys-without-supporting-indexes.md) | 🟡 Medium | Performance | ~85 foreign-key columns (40 operational + 45 audit) have no index whose leading column is that FK, so every cascade or SET NULL from tenants, clients or users scans the child table | Confirmed |
| ✅ Done | [DAT-023](DAT-023-every-login-rewrites-the-users-row-through-all-its-indexes.md) | 🟡 Medium | Performance | Every login rewrites the users row through all of its indexes, because last_login_at is indexed | Confirmed |
| 🟨 Partial | [DAT-024](DAT-024-admin-user-search-and-paging-scan-the-whole-tenant.md) | 🟡 Medium | Performance | Admin user search and paging scan the whole tenant: a six-column OR of LIKE '%…%' over a join, and an exact COUNT on every page | Confirmed |
| ✅ Done | [DAT-026](DAT-026-user-list-first-page-walks-other-tenants-users.md) | 🟡 Medium | Performance | The user list's first page is not kept inside the tenant: its count and its page walk the other tenants' users, about 1.1 s at 1.1M users | Confirmed |
| ✅ Done | [DAT-027](DAT-027-auth-event-and-audit-lists-count-the-whole-tenant-on-every-page.md) | 🟡 Medium | Performance | The auth-event and audit-log lists run an exact COUNT on every page request: no cap and no `total_is_estimate` | Confirmed |
| ✅ Done | [DAT-016](DAT-016-enum-and-jsonb-columns-without-check-constraints.md) | ⚪ Low | Data integrity | 14 enum-like columns and ~20 JSONB configuration columns have no CHECK constraint, so any typo or stray direct write is stored and only fails later at read time | Confirmed |
| ✅ Done | [DAT-017](DAT-017-nullable-columns-mapped-to-non-pointer-fields.md) | ⚪ Low | Tech debt | ~35 nullable columns are mapped to non-pointer Go fields (and a few NOT NULL columns to pointers), so "absent" is stored as `''` or `0` in some paths and NULL in others | Confirmed |
| ✅ Done | [DAT-018](DAT-018-random-uuid-v4-keys-on-high-insert-unique-indexes.md) | ⚪ Low | Performance | Public IDs are random UUIDv4 everywhere, so the UNIQUE uuid index on every high-insert table takes random-page inserts | Confirmed |
| 🟨 Partial | [DAT-019](DAT-019-tables-redeclared-by-up-to-eight-diverging-projection-structs.md) | ⚪ Low | Tech debt | 75 tables are mapped by 133 Go structs — `tenants` and `clients` are each re-declared 8 times with different columns and tags, and some adapters can write those partial copies back | Confirmed |
| 🟨 Partial | [DAT-020](DAT-020-repository-layer-conventions-are-inconsistent.md) | ⚪ Low | Tech debt | The repository layer has no single convention — unscoped base CRUD on tenant tables, mixed not-found semantics, a cross-tenant `ListAll`, and stale schema comments | Confirmed |
| ✅ Done | [DAT-021](DAT-021-service-list-pages-run-two-count-queries-per-row.md) | ⚪ Low | Performance | Service list pages run two COUNT queries per row, ignore their errors, and the helper's comment says the opposite | Confirmed |
| 🟨 Partial | [DAT-028](DAT-028-refresh-grant-costs-25-round-trips-and-two-signatures.md) | ⚪ Low | Performance | A refresh grant costs 25 database round trips and two RSA signatures, about 8 ms of CPU: 50 back-to-back refresh chains saturate a 4 vCPU host | Confirmed |
| ✅ Done | [DAT-029](DAT-029-load-tier-plan-check-cannot-capture-capped-counts.md) | ⚪ Low | Test gap | The load tier's plan check fails every "with total" list case: GORM dry-run cannot capture the capped count | Confirmed |
<!-- index:end -->

See [MODEL-CATALOG.md](MODEL-CATALOG.md) for the per-table view (75 tables).
