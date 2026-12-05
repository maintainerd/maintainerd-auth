# DAT-018: Public IDs are random UUIDv4 everywhere, so the UNIQUE uuid index on every high-insert table takes random-page inserts

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Best practice |
| Severity | Low |
| Confidence | Confirmed (re-audit 2026-11-28) for the code facts: 125 `uuid.New()` call sites, zero `uuid.NewV7()`, `gen_random_uuid()` defaults, and `UNIQUE (auth_event_uuid, created_at)` at `060_create_auth_events_table.go:68`. The latency cost is still unmeasured (needs `pg_stat_statements` / `pgstattuple` on a load-test DB). |
| Mode | Both |
| Component | `BeforeCreate` hooks using `uuid.New()` in every `model_*.go`; `DEFAULT gen_random_uuid()` in migrations 010, 017, 018, 024, 028, 033, 037-049, 057, 060-073, 077 |

## Summary
The internal key / public key split is done well: every table has a `BIGSERIAL` PK and a `UUID` public ID, APIs expose only UUIDs, and the webhook/broker delivery adapter maps internal tenant and user IDs to UUIDs before anything leaves the service. The public IDs are UUIDv4, though. On the tables written on every login or token call, the UNIQUE index on that random column means each insert touches a random leaf page. Cache hit rate falls and page splits rise once the index outgrows memory. `auth_events` makes it worse: its unique key is `(auth_event_uuid, created_at)` with the random column first.

## Evidence
- `uuid.New()` in BeforeCreate hooks (e.g. `oauth/model_oauth_authorize_request.go:42-46`, `user/model_user.go:57-61`), and `gen_random_uuid()` defaults (e.g. `061_create_oauth_authorization_codes_table.go:15`, `062…:14`).
- `060_create_auth_events_table.go:68`: `ADD CONSTRAINT uq_auth_events_uuid_created UNIQUE (auth_event_uuid, created_at)`.
- Hot insert tables with a random unique uuid: `auth_events`, `oauth_authorization_codes`, `oauth_refresh_tokens`, `oauth_authorize_requests`, `oauth_par_requests`, `oauth_consent_challenges`, `user_sessions`, `integration_event_outbox`, `webhook_delivery_history`, `oauth_dpop_nonces`, `management_audit_log`.
- Good practice already in place: `event/delivery_adapter.go:56-90` resolves `tenant_id` / `actor_user_id` to UUIDs before delivery.

## Impact / failure scenario
Beyond tens of millions of rows per table, insert latency and WAL volume on the token and session paths grow noticeably, and index bloat rises after the cleanup deletes (DAT-008).

## Recommended fix
Generate UUIDv7 (time-ordered; `github.com/google/uuid` has `uuid.NewV7()`) in the BeforeCreate hooks, and drop the `gen_random_uuid()` defaults or replace them with a v7 function. This changes no API contract. For `auth_events`, order the unique key as `(created_at, auth_event_uuid)`.

## Checklist
| # | Item (file / table) | Status |
|---|---|---|
| 1 | Shared helper `ids.New()` returning UUIDv7, used by all BeforeCreate hooks | ⬜ Todo |
| 2 | Replace `gen_random_uuid()` defaults on hot tables | ⬜ Todo |
| 3 | `auth_events` unique key column order | ⬜ Todo |
| 4 | Internal BIGINT PKs never exposed in API DTOs (checked `*/types.go`, delivery adapter) | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | BeforeCreate assigns a version-7 UUID | unit | ⬜ Todo |

## Related
DAT-014.

## Re-audit 2026-11-28
Re-checked in code: no UUIDv7 generation exists anywhere outside tests, 125 non-test `uuid.New()` calls, and the auth_events unique key still leads with the random column. The ticket's facts are confirmed. Severity stays Low because the cost only shows at large row counts and has not been measured.

## Fix 2026-11-28 (second pass)
Commit `c9b07638`.
- Item 1: all 74 non-test `BeforeCreate` hooks that mint a public id now use `uuid.Must(uuid.NewV7())` (google/uuid v1.6.0) instead of `uuid.New()`. That covers every hot table in the ticket (auth events, codes, refresh tokens, authorize, PAR, consent, sessions, outbox, deliveries, DPoP nonces, management audit). None of these ids is a secret: tokens and codes are separate random values. No helper was added; the call reads the same everywhere. Test `TestAuthEvent_BeforeCreate_UsesUUIDv7` (version 7, time-sorted; failed before). All 17 touched packages pass.
- Item 3, not done on purpose: with v7, `auth_event_uuid` is itself time-ordered, so `UNIQUE (auth_event_uuid, created_at)` already appends. Reordering it to `(created_at, auth_event_uuid)` would also stop it serving `FindByUUIDAndTenantID` (`WHERE auth_event_uuid = ?`).
- Item 2, not done: the `gen_random_uuid()` defaults only apply when Go does not set the id, and every hot-table model sets it. Postgres 17 has no built-in v7 function (`uuidv7()` arrives in 18).
