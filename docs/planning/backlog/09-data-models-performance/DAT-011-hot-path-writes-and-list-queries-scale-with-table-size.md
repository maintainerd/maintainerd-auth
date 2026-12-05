# DAT-011: Query cost grows with table size on hot and public paths — a session write on every request, an uncached PDP, `/setup/status` loading every tenant, full-history audit scans, and keyset pages that skip rows when sorted

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code); plan-level effects (non-HOT updates, partition scans) are Likely — confirm with `EXPLAIN (ANALYZE, BUFFERS)` and `pg_stat_user_tables.n_tup_hot_upd` on a seeded DB |
| Mode | Both |
| Component | `internal/authn/service_session.go`, `repository_user_session.go`; `internal/iam/service_policy_bundle.go`; `internal/setup/service_setup.go`; `internal/authevent/repository_event.go`; `internal/user/repository_user.go`; `internal/platform/database/base_repository.go` |

## Summary
None of these is a single outage. Together they mean throughput falls as data grows:
- Every authenticated request updates `user_sessions.last_active_at`, an indexed column, so each touch is a non-HOT update that rewrites index entries.
- The PDP `Authorize` re-reads the service and its policies from Postgres and JSON-decodes every document per decision, with no cache.
- The unauthenticated `/setup/status` loads every tenant row to compute `len > 0`.
- Per-tenant auth-event retention runs one DELETE over every partition with a correlated subquery and a per-row PL/pgSQL trigger.
- List endpoints combine leading-wildcard `LIKE`, exact `COUNT(*)` and DISTINCT joins.
- Keyset pagination is bolted onto a user-chosen ORDER BY, so cursors and sort order disagree.

## Evidence
- Session touch, on every request through `platform/middleware/session_middleware.go:109`: `authn/service_session.go:319` → `repository_user_session.go:77-81` `Update("last_active_at", now)`. The column is indexed: `047_create_user_sessions_table.go:48-49` `(user_id, last_active_at DESC) WHERE revoked_at IS NULL`.
- PDP: `iam/service_policy_bundle.go:101-107` calls `PolicyBundle` → `FindByNameAndTenantID` (`:61`) + `FindPoliciesByServiceID` (`:69`) + `json.Unmarshal` per policy (`:80`) on every `Authorize`.
- Setup status: `setup/routes.go:20` (public) → `setup/service_setup.go:120` `tenants, err := s.tenantRepo.FindAll()`; also at `:172` and `:271`. The console calls it on load (`web/console/src/hooks/useSetup.ts:28`).
- Retention: `authevent/repository_event.go:220-239`, `DELETE FROM auth_events WHERE created_at < ? - (SELECT … FROM tenant_settings WHERE tenant_id = auth_events.tenant_id)`. No partition pruning is possible, and `trg_protect_auth_events_immutable` fires per row. All of it runs in one transaction (`:216`).
- Search: 48 `ApplyILike` / `LIKE ?` sites, and no `pg_trgm` index exists (the only mention is a comment, `006_create_services_table.go:66`). Users list: `user/repository_user.go:333-335` `Distinct("users.*")` + identity join, and `:359-362` a six-column `LOWER(...) LIKE '%x%'` across users and profiles.
- Keyset vs sort: `authevent/repository_event.go:140` applies `Order(SanitizeOrder(sort_by …))`, then `:157` → `base_repository.go:375-378` adds `WHERE auth_event_id < cursor ORDER BY auth_event_id DESC`. With `sort_by=event_type` (allowed, `base_repository.go:18`) the cursor no longer matches the order, so pages skip or repeat rows. Users do the same at `user/repository_user.go:385-394`. Both also run an exact `COUNT(*)` on every page (`repository_event.go:147-149`).

## Impact / failure scenario
- At a few thousand requests per second the session table becomes the hottest write target, with constant index churn and bloat.
- Core's per-request `Authorize` calls double DB QPS.
- Anyone can hammer `/setup/status` to make the server read the whole tenant table.
- The nightly retention DELETE on a 500M-row `auth_events` runs for hours and holds a huge transaction.
- Admins paging sorted audit logs silently miss events.

## Recommended fix
1. Touch sessions at most every N seconds (`WHERE user_session_id = ? AND last_active_at < now() - interval '60 s'`), and drop `last_active_at` from the index or move the idle check to Redis.
2. Cache policy bundles per `(tenant, service)` keyed by the bundle version (the code already computes one), and invalidate on policy or attachment change.
3. `/setup/status`: `SELECT EXISTS (SELECT 1 FROM tenants)`, and memoise once setup is complete.
4. Retention: delete per partition and per tenant in bounded batches; drop whole partitions when every tenant's retention allows it.
5. Add `pg_trgm` GIN indexes for the searched columns that matter (users.email/username, profiles names), or move to prefix search. Make totals optional or estimated on big tables.
6. Keyset only on the cursor's own column: either fix ORDER BY to `(created_at, id)` with a composite cursor, or reject `sort_by` when `cursor` is used.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | Session touch on every request — `service_session.go:319` | ⬜ Todo |
| 2 | PDP bundle per decision — `service_policy_bundle.go:101` | ⬜ Todo |
| 3 | `/setup/status`, `CreateTenant`, `CreateAdmin` `FindAll()` — `service_setup.go:120,172,271` | ⬜ Todo |
| 4 | Per-tenant auth-event retention DELETE — `repository_event.go:214` | ⬜ Todo |
| 5 | Substring search without trigram indexes (users, roles, clients, IdPs, APIs, permissions, …) | ⬜ Todo |
| 6 | Users list DISTINCT + join + COUNT — `repository_user.go:318-375` | ⬜ Todo |
| 7 | Keyset cursor vs `sort_by` — `repository_event.go:140/157`, `repository_user.go:385/394` | ⬜ Todo |
| 8 | Exact COUNT per page on auth events — `repository_event.go:147` | ⬜ Todo |
| 9 | Keyset helper exists and avoids OFFSET (`base_repository.go:362-397`) | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Paging auth events with `sort_by=event_type` returns every row exactly once | integration | ⬜ Todo |
| 2 | Two requests within 60 s cause one session UPDATE | unit | ⬜ Todo |
| 3 | `EXPLAIN` regression checks for the users list and token issuance on a seeded 1M-row DB | integration (load) | ✅ Done |

## Related
PLT-009 (partition drop ignores tenant retention), IAM-007 (REST PDP unreachable), DAT-014 (unused indexes), DAT-015 (FK columns without indexes).

## Fix 2026-11-28 (second pass)
Commit `69afe997`.
- Item 1: `ValidateAndTouch` writes `last_active_at` only when the session has been idle at least `sessionTouchInterval` (60 s, or half the idle timeout if that is shorter, so an active session can never idle out). Test: `TestSessionService_ValidateAndTouch/recently_active_session_is_not_rewritten` and `/touch_interval_is_capped_by_half_the_idle_timeout` (they do not build on the old code). The existing "touch error is non fatal" case now uses a session idle for 2 minutes.
- Item 3: new `TenantRepository.AnyExists()` (`SELECT EXISTS (SELECT 1 FROM tenants WHERE deleted_at IS NULL)`) replaces `FindAll()` in `GetSetupStatus`, `CreateTenant` and `CreateAdmin`. Test `TestTenantRepository_AnyExists`. The setup mock derives `AnyExists` from `findAllFn`, so the 26 setup cases run unchanged.
- Item 4: `DeleteExpiredByAuditConfig` deletes in batches of 10,000 rows, one short transaction each, with a `LEFT JOIN tenant_settings` instead of a correlated subquery, and a `created_at < now - 1 day` floor so the newest partition is never scanned. SQL checked against real Postgres.
- Item 7: the auth-event list no longer applies the caller's `sort_by` before the keyset; pages are `auth_event_id DESC` (newest first, as before), so no row is skipped or repeated. `sort_by`/`sort_order` are ignored on this endpoint (the console sends neither). The users list already moved to offset paging (`7734d5f4`).
- `TestAuthEventRepository_FindPaginated` (now expects `ORDER BY auth_event_id DESC` only) and `TestAuthEventRepository_DeleteExpiredByAuditConfig` fail on the old code.
Left:
- Item 2, PDP bundle cache. Safe invalidation needs hooks on policy, attachment and service writes. A TTL cache would let a revoked policy keep authorizing until expiry, so this needs an owner decision.
- Item 5, trigram indexes. `pg_trgm` needs CREATE EXTENSION rights on the target DB.
- Items 6 and 8: optional or estimated totals. This is an API/UX decision.

## Fix 2026-11-28 (sweep)
Re-verified on HEAD; not changed. Recommendations for the owner, following Keycloak/Cognito:
- Item 2 PDP cache: do it only with explicit invalidation (policy, attachment and service writes bump a per-tenant generation, like `InvalidateRoleChange`); no TTL-only cache, since a revoked policy must stop authorizing at once.
- Item 5 trigram search: `pg_trgm` is a trusted extension on Postgres 13+, so the database owner can `CREATE EXTENSION` it without superuser; it can go in the users create migration with `gin (lower(email) gin_trgm_ops)` style indexes once the owner confirms managed-DB targets allow it.
- Items 6 and 8: Keycloak and Cognito list APIs do not return exact totals (Cognito uses a pagination token, Keycloak a separate `/count`). The industry answer is to make `total` optional (`?count=true`) and default it off for large tables; that is an API change the console must follow.

## Fix 2026-11-28 (sweep 3)
Item 5 done (commit `745564ba`). Migration 029 creates `pg_trgm` (trusted on Postgres 13+, so the DB owner can create it) and GIN trigram indexes on `lower(username)`, `lower(email)`, `lower(phone)` (partial, `deleted_at IS NULL`); 035 adds them on the profile name columns. They match `ApplyILike`'s `LOWER(col) LIKE '%x%'`. Proof on Postgres 17 with 50k users: `lower(username) LIKE '%user4242%'` plans a Bitmap Index Scan on `idx_users_username_trgm`; the email filter uses `idx_users_email_trgm`. `TestIndexHygiene` lists the six GIN indexes with their query.
- Limit: the users list's free-text `search` ORs columns of users and profiles across a join, which no index serves; the per-field filters are indexed.
Left:
- Item 2 (PDP bundle cache): not done. Industry answer (Keycloak caches authz policies with cluster-wide invalidation): cache per (tenant, service) with a Redis generation bumped by every write to `policies`, `service_policies` and `services`. The safe way to catch every write is a GORM after-create/update/delete callback on those tables that bumps the generation, plus the same bump from any raw SQL. Left because a missed hook keeps a revoked policy authorizing, and that needs its own reviewed change.
- Items 6/8 (exact totals): the console's auth-event and users lists use `total`; making it optional is an API + console change (Cognito/Keycloak return no totals; the standard answer is `?count=true` with totals off by default).

## Fix 2026-12-05
Item 2 (owner decision D3): the PDP caches each principal's resolved policy set (parsed active documents + version, never a decision) in Redis via `internal/platform/cache` (`PolicySetGeneration` / `GetPolicySet` / `SetPolicySet` / `InvalidatePolicySets`), keyed by tenant, principal type, principal and a deployment-wide version counter. Policy update/status/delete, role-policy attach/detach and service-policy assign/remove plus service update/status/delete call `AuthorizationTokenInvalidator.InvalidatePolicySets`; every user-context invalidation (role assignment, membership, user status, tenant-wide) bumps the same version. The version is read before the DB load, so a concurrent invalidation cannot pin a stale set. `PDP_POLICY_CACHE_TTL` (default 60s, allowed 0–60s, 0 = off) backstops a lost invalidation. Redis miss/error reads the DB; a DB error still denies.
Items 6 and 8 (owner decision D2): every REST list accepts `include_total=false` (default true; console unchanged), gRPC `Pagination.include_total` (proto additive, `PageMetadata.total_omitted`). One switch on the request context, honoured by `database.CountTotal` (PaginateQuery, BaseRepository.Paginate, auth-event keyset list, management audit log); the response omits `total`/`total_pages`. The users list (item 6) and auth-event list (item 8) skip their COUNT with it. Also removed the duplicate COUNT in the service list repository.

**Tests:** `internal/iam` TestServiceAuthorization_PolicySetCache (hit, per-key, invalidation by policy/role-policy/service-policy path, user context, tenant, TTL backstop, Redis down never fails open, corrupt entry, TTL 0, service bundle), TestResolvedPolicySet_RoundTrip, TestRoleService_DetachPolicy_InvalidatesPolicySets, policy Update/SetStatus/Delete and service AssignPolicy/RemovePolicy success cases assert the invalidation; `internal/platform/cache` TestPolicySets; `internal/platform/config` TestParsePDPPolicyCacheTTL; `internal/platform/database` TestPagination_IncludeTotal; `internal/platform/pagination` TestIncludeTotal, TestPaginatedResponseDTO_MarshalJSON; `internal/platform/middleware` TestIncludeTotalMiddleware; `internal/platform/grpcutil` TestPageProto, TestIncludeTotalUnaryInterceptor; integration TestListTotal_IncludeTotalFalseOmitsTheCount.

**DB:** none

## Fix 2026-12-05 (test-plan row 3)
`tests/load/explain_test.go` (build tag `load`, `make test-load-plans`, nightly job **Query plans (1M rows)**) seeds 1,000,000 users across four tenants (50 / 30 / 19 / 1 %) on the real migrations, with a default profile and an identity per user, 600k sessions (a third revoked), 600k refresh tokens, 100k authorization codes and 3M auth events. It captures the SQL the real repositories send through a GORM dry-run session and runs `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` on it. The test fails on a `Seq Scan` of a large table or a plan that uses none of the expected indexes. Covered: the users list (first page, page 50 and a status filter without a total; username and email filters, and the 1 % tenant, with a total); authorization code and refresh token by hash; a user's active refresh tokens for a client; a session by UUID, a user's active sessions and their count; the auth-event keyset page and first offset page.

The harness lesson: in a dry run GORM does not reset `Statement.SQL`, so a `Find` after a `Count` on the same statement re-sends the COUNT. The recorder resets the SQL after capturing, as a real execution does. It also ignores the dry run GORM uses to render `IN (?)` subqueries.

Findings at 1M users, fixed by editing the create migrations in place:
- **Auth-event keyset page:** it walked every tenant's events by primary key and filtered by tenant, so its cost grew with the other tenants' volume (134 shared buffers, 1.2 ms for the 1 % tenant). New `idx_auth_events_tenant_event_id (tenant_id, auth_event_id DESC)` (060): 56 buffers, 0.4 ms.
- **A tenant's exact user count** (users list with a total): a parallel `Seq Scan` of all users, 99 ms for a 10k-user tenant. New `idx_user_identities_tenant_user (tenant_id, user_id)` (030) and `idx_users_live_id (user_id) WHERE deleted_at IS NULL` (029) make it an index-only nested loop (46–76 ms), and the users list's tenant filter reads identities index-only on every page. A count stays O(tenant size); `include_total=false` (D2) remains the answer for very large tenants.
- Everything else was already index-served: token lookups 3–4 buffers, session lookups 4–5 buffers (via `idx_user_sessions_last_active_at` / `idx_user_sessions_user_active`), users first page 65 buffers / 0.5 ms, page 50 5.9k buffers / 2.8 ms, trigram filters about 630 buffers / 11–16 ms.

`TestIndexHygiene` passes with the new indexes. The integration harness and `server.NewTestRouters` also build under the `load` tag. `docs/operations/load-testing.md` §3 now points at the automated check instead of hand-written EXPLAINs.

