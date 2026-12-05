# Load Testing & Scale Validation

Validates that the scalability design (cleanup runners, hot-path indexes, keyset pagination, `auth_events` monthly partitioning) holds at **1M+ users**. The query-plan check runs nightly (step 3); the k6 run is a **manual pre-release gate** against a throwaway database.

## 1. Provision a throwaway DB and run migrations

Bring up a disposable Postgres, point the app at it, and let it run migrations at startup (they are ordered + advisory-locked). Never run this against production data.

## 2. Seed to scale

```bash
psql "$DATABASE_URL" -v tenant_id=<seeded-tenant-id> -f tests/load/seed_load_data.sql
```

This inserts ~1,000,000 `users` and ~5,000,000 `auth_events` spread across 12 months so multiple monthly partitions are populated. Create **one** real login user through the app (the seeded bcrypt column is not a valid login credential) for the login path.

## 3. Verify query plans (no full-table scans on hot paths)

This step is automated: `make test-load-plans` (and the nightly **Query plans (1M rows)** job) runs `tests/load/explain_test.go`. It starts Postgres 17 in a container, applies the real migrations, seeds about 1,000,000 users across four tenants (50 / 30 / 19 / 1 %) with profiles, identities, sessions, refresh tokens, authorization codes and three auth events per user, then captures the SQL the real repositories send (a GORM dry-run session, not hand-written SQL) and runs `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` on it. It fails when a plan sequentially scans a large table or uses none of the indexes the query is meant to use. The queries covered:

- users list: first page and page 50 without a total, a status filter, username and email filters with a total, and the smallest tenant with a total;
- token issuance: authorization code by hash, refresh token by hash, active refresh tokens of a user and client;
- session lookup: active session by UUID, a user's active sessions and their count;
- auth events: the keyset page (`cursor`) and the first offset page.

The test log ends with each plan's outline, execution time and shared buffers. `LOAD_USERS=100000` gives a quick local run. Attach the log of the release run to K7.

## 4. Run the load test

```bash
k6 run \
  -e BASE_PUBLIC=https://public-api.auth.maintainerd.local \
  -e BASE_PRIVATE=https://private-api.auth.maintainerd.local \
  -e CLIENT_ID=<client_id> -e ADMIN_TOKEN=<bearer> \
  -e TEST_EMAIL=<login-user-email> -e TEST_PASSWORD=<password> \
  tests/load/auth_load.js
```

## 5. p95 targets (encoded as k6 thresholds — a breach fails the run)

| Hot path | p95 target |
|---|---|
| Password login | < 400 ms |
| User list (keyset) | < 300 ms |
| Auth-events list (partitioned) | < 300 ms |
| Overall error rate | < 1% |

## 5a. OAuth and PDP hot paths

Each script documents its variables in its header; checks are strict (a wrong status fails the check, and a failed threshold fails the run).

| Script | Covers | Threshold |
|---|---|---|
| `tests/load/oauth_load.js` | client_credentials at 500 rps, refresh rotation per VU, discovery/JWKS at 2k rps, per-IP 429 | p95 < 150 ms / 300 ms / 20 ms |
| `tests/load/oauth_code_introspect_load.js` | authorization code + PKCE (with a sampled replay that must be `invalid_grant`), userinfo, introspect; run `tests/load/seed_jti_denylist.sh 100000` first | p95 < 300 ms (code), < 50 ms (introspect, userinfo) |
| `tests/load/pdp_ghz.sh` | gRPC `AuthorizationService/Authorize` against 50 policies × 20 statements (seeds them, checks the request is allowed, then `ghz`) | p95 < 5 ms, every call OK |

## 6. Sign-off

Attach the k6 summary and the `EXPLAIN ANALYZE` plans to the release checklist item K7 before tagging. Re-run whenever a hot-path query or index changes.
