# Load Testing & Scale Validation

Validates that the scalability design (cleanup runners, hot-path indexes, keyset pagination, `auth_events` monthly partitioning) holds at **1M+ users**. The query-plan check runs nightly (step 3); a short **smoke** of every k6 script and the PDP benchmark runs nightly against a stack started inside the job ([§7](#7-nightly-smoke-ci-stack)); the **scale job** weekly measures the same paths on a bulk-seeded database ([§8](#8-scale-baseline-tst-030)); the full k6 run is a **manual pre-release gate** against a throwaway database.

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
  -e BASE_PUBLIC=https://identity-api.auth.maintainerd.local \
  -e BASE_PRIVATE=https://console-api.auth.maintainerd.local \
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

### PDP at the configured limit (IAM-030)

The per-principal budget is shared through Redis, so it holds however many
replicas serve the load. With `PDP_RATE_LIMIT_PER_MINUTE=120` on every
replica, behind one load balancer, drive one service token above it for one
window:

```bash
ghz --insecure --proto proto/maintainerd/auth/v1/authorization.proto --import-paths proto \
  --call maintainerd.auth.v1.AuthorizationService/Authorize \
  -d '{"action":"service:read","resource":"auth:load/target"}' \
  --metadata "{\"authorization\":\"Bearer $SERVICE_TOKEN\"}" \
  --rps 10 --duration 60s --format json "$GRPC_ADDR" \
  | jq '.statusCodeDistribution'
```

Expect at most 120 `OK` (fewer if the run straddles two windows, never more
than 240) and the rest `ResourceExhausted`, whatever the replica count. With
the budget unset, the same run is charged to `GRPC_RATE_LIMIT_PER_MINUTE`.
For a latency benchmark such as `pdp_ghz.sh` at 200 rps, raise
`PDP_RATE_LIMIT_PER_MINUTE` above the rate first, or the run measures the
limiter.

## 6. Sign-off

Attach the k6 summary and the `EXPLAIN ANALYZE` plans to the release checklist item K7 before tagging. Re-run whenever a hot-path query or index changes.

## 7. Nightly smoke (CI stack)

The **Load smoke (k6 + ghz)** job of `.github/workflows/dast.yml` needs no deployed environment. It builds the release image from the commit, starts it with `tests/load/stack/up.sh`, and runs `tests/load/stack/smoke.sh`:

- **Stack** (`tests/load/stack/compose.yml`, images pinned by digest): the release image in production mode (`APP_ENV=production`, gRPC on TLS) behind an nginx TLS edge (`api.stack.test`, `console.stack.test`, `identity.stack.test`), Postgres 17 over TLS and Redis 7. `gen-secrets.sh` generates a per-run CA and leaf, the JWT keypair, the encryption and HMAC keys and the setup token in `.run/` (git-ignored).
- **Seed** (`seed.py`, through the real API): first-run setup, the admin's TOTP enrolment and step-up, the tenant's access-token lifetime and step-up window at their 60-minute maximum, a login user and an OAuth user, a public SPA client (code + PKCE, no consent), an m2m client, an IAM service with its own m2m client, and one refresh token per refresh VU. All credentials are generated; `.run/seed.env` holds the variables the scripts read.
- **Client addresses.** Per-IP limits would throttle a run from one generator, so `tests/load/lib.js` gives every request its own `X-Forwarded-For` address in 198.18.0.0/15; the stack trusts the generator's hop (`TRUSTED_PROXY_CIDRS`). The rate-limit scenario uses one fixed address. A deployment that does not trust the generator ignores the header.
- **Strict statuses.** `lib.js` sets k6's expected statuses to 200/201/204, so `http_req_failed` counts a 401 (or any other error) as a failure; a request that expects an error (a wrong password, a replayed code, the rate limit) declares it. Every script has `http_req_failed: rate<0.01`.

| Step | Shape (smoke) | Thresholds (smoke) |
|---|---|---|
| `auth_load.js` | 3 iterations/s for 1 min, up to 20 VUs (case 9) | login and login-failure p95 < 400 ms, lists p95 < 300 ms, checks 100 %, errors < 1 % |
| `oauth_load.js` | client_credentials 5/s, refresh 5 chains × 5, metadata 50/s, then the per-IP 429 | client_credentials p95 < 600 ms, refresh p95 < 300 ms, metadata p95 < 100 ms, checks 100 % (client_credentials > 99.9 %), errors < 1 % |
| `seed_jti_denylist.sh 100000` | 100k `jti:deny:` keys in Redis (case 5) | — |
| `oauth_code_introspect_load.js` | code + PKCE 5 flows/s with a 5 % replay, introspect 5/s, for 1 min (cases 3, 5) | authorize and token p95 < 300 ms, introspect p95 < 600 ms, userinfo p95 < 50 ms, every flow redeemed once, errors < 1 % |
| `pdp_ghz.sh` | 50 policies × 20 statements, `Authorize` at 8 rps for 30 s (case 6) | every call OK, p95 < 20 ms |

Smoke rates stay under the server's fixed budgets: one OAuth client gets 600 successful token responses a minute, and one service principal 600 gRPC calls a minute. The smoke uses the full-run latency targets for client_credentials (p95 < 150 ms), introspection (p95 < 50 ms) and `Authorize` (p95 < 5 ms); the wider 600 ms and 20 ms bounds went with OAU-039 (verified client secrets are cached, so only a client's first check per replica pays bcrypt) and IAM-034 (decoded policy sets are kept in process). The full run (`SCENARIO=full`, `GHZ_RPS` unset) adds the full rates and the p99 bound.

`smoke.sh` writes each k6 summary (`<script>.json`), `pdp_ghz.log` and `summary.md` to `.run/results/`, uploaded as the `k6-summary` artifact. On `main`, a step that fails now and passed in the previous run opens or comments on the issue **Nightly load smoke regression** (`tests/load/stack/regressions.py`, `report-regression.sh`).

Locally (Docker, plus `jq`, `ghz` and `grpcurl` on `PATH`):

```bash
docker build -t maintainerd-auth:ci .
tests/load/stack/up.sh && tests/load/stack/smoke.sh
docker compose -f tests/load/stack/compose.yml down -v
```

## 8. Scale baseline (TST-030)

The **Scale baseline** workflow (`.github/workflows/scale.yml`, weekly and on `workflow_dispatch`) measures auth on a database of production-like volume. It reuses the nightly stack of §7 (release image in production mode, Postgres 17 over TLS, Redis 7) and changes only how the data gets there.

| Piece | What it does |
|---|---|
| `tests/load/stack/scale-seed.sh` + `tests/load/scale/seed.sql` | Seeds inside Postgres with `generate_series`, never through the API: `SCALE` users in the stack tenant (each with an identity and a default profile, 5 sessions, 20 refresh tokens and 5 `auth_events`), and 100k users with identity and profile in a second tenant (`scale-b`). Refresh tokens: 10 % expired within the last 7 days, 5 % revoked within the last 7 days, 85 % live. Events spread over 180 days, so 7 monthly partitions hold rows. Postgres is tuned for the load (`shared_buffers` 4 GB, `maintenance_work_mem` 1 GB, `max_wal_size` 8 GB, `synchronous_commit=off` in the seed sessions only), then `VACUUM ANALYZE`. The script fails unless the row counts equal the promise, and, before loading, unless the estimated size fits the disk. |
| `tests/load/stack/scale-run.sh` | With the app stopped (its 5-minute cleanup runner would purge the backlog under the seed), times the refresh-token purge. Then starts the app and runs `auth_load.js`, `oauth_load.js`, `oauth_code_introspect_load.js` (`SCENARIO=scale`) and `pdp_ghz.sh` at 10x the smoke rate, then reads table and index sizes and the HOT ratio. |
| `tests/load/stack/scale_report.py` | Builds `report.json` / `report.md` (job summary, `scale-report` artifact, 90 days) and compares with the last completed run on `main` of the same `SCALE`. |

`SCENARIO=scale` is the smoke shape at `RATE_MULT` (default 10): `client_credentials` 50/s, metadata 500/s, code + PKCE 50 flows/s, introspect/userinfo 50/s, `Authorize` 80 rps. Three things differ from a plain 10x, each for a measured reason:

- **Login runs at 2x** (`LOGIN_RATE_MULT`, 12 password checks a second). At 10x the bcrypt checks saturate the 4 vCPUs that also host Postgres and k6, and the p95 is the queue (29 s p95 in the first attempt, at 100k users).
- **Refresh: a burst, then a paced rate.** 50 chains (`REFRESH_VUS`, 5 x `RATE_MULT`) send their first refresh at once (`name:refresh_burst`, p95 < 2 s): more refreshes in flight than the 25-connection pool, which wedged the server until OAU-041. Each chain then refreshes 4 more times, once a second on its own slot (chain i at i/50 of each second), so the paced refreshes (`name:refresh`, p95 < 300 ms) arrive evenly at 50 a second, the `client_credentials` rate. Back-to-back chains are a closed loop, which on this runner measures the queue (see *Refresh at 50 chains*).
- The per-client token budget and the PDP per-principal budget are raised (`compose.scale.yml`), or the run measures the limiters. `max_concurrent_sessions` is raised so concurrent code flows signing in as one user are not revoked by the cap of 5.

The admin search probes (rare term: one user; common term: a last name shared by 5 % of the users; a keyset page at the middle of the tenant's users, newest first) run after the login scenario, so a saturated hash pool does not skew them.

### Choosing N

10M users with 200M refresh tokens, 50M sessions and 50M events does not fit a standard GitHub-hosted runner (4 vCPU, 16 GB RAM, about 14 GB free disk out of the box). Measured, with the ratios above, on a 4 vCPU / 15 GB VM with Docker:

| SCALE (+100k in the second tenant) | Rows seeded (tokens / sessions / events) | Seed | Database | Per user |
|---|---|---|---|---|
| 100,000 (+10k) | 2M / 0.5M / 0.5M | 170 s | 1.73 GiB | about 16 KB |
| 1,000,000 (+100k) | 20M / 5M / 5M | 1,781 s | 16.4 GiB | about 16 KB |

Extrapolated to 10M users (**computed from the two rows above, not measured**): about 165 GiB of data plus up to 8 GB of WAL, a seed of at least 5 hours (the seed rate fell by about 10 % from 100k to 1M), a refresh-token purge of about 6 minutes if linear (4.4 s at 100k, 36 s at 1M), about 180 GiB of disk with WAL and slack. That needs a larger runner and the 6-hour job limit is too tight. The workflow takes the runner label (`runner` input) and `scale` for it; set both, and `timeout-minutes` allows 350.

Not extrapolated: latencies. The 1M run moved the user list, the auth-events list and login by orders of magnitude against the 100k run (*Findings*), so no latency at 10M is claimed here. Run it.

**Default `scale` = 1,000,000**: 16.4 GiB of data, an estimated 28 GiB needed with WAL and slack, 30 minutes of seed. The job removes the runner's preinstalled toolchains (dotnet, Android, GHC) before it starts, and `scale-seed.sh` stops with a clear message if the estimate does not fit the free disk. It fits a GitHub-hosted runner: run 51760736866 (2026-12-25) seeded for 55 minutes and finished in 74.

### Regression tolerance

`scale_report.py compare` fails the job (and, on `main`, opens or comments on **Weekly scale regression**) when a metric is worse than the last run **by more than the percentage and by more than the floor**:

| Metric | Tolerance | Floor |
|---|---|---|
| p95 latency | +25 % | 5 ms |
| Refresh-token purge | +50 % | 5 s |
| Table or index size | +10 % | 64 MiB |
| HOT-update ratio on `users` | -5 points | |

A run of another `SCALE` or tokens-per-user compares nothing. The thresholds inside the k6 scripts (the p95 targets of §5 and §7) still apply and fail their step; the report records the numbers either way.

### First measured report

Both runs: this branch's server, the pinned images of §7, one run each. A single run has noise: three builds of the same login path measured 149, 124 and 167 ms p95.

| p95 (ms unless noted) | 100k users | 1M users | Target |
|---|---|---|---|
| Password login (2x smoke) | 167 | 4,302 | 400 |
| Refresh-token rotation (20 chains) | 370 | 356 | 300 |
| Introspect | 52 | 48 | 50 |
| `Authorize` (gRPC, 80 rps) | 2.6 | 2.4 | 5 |
| OAuth `/authorize` / code exchange / userinfo | 8.3 / 11.2 / 3.2 | 7.1 / 10.3 / 2.6 | 300 / 300 / 50 |
| `client_credentials` | 8.4 | 9.7 | 150 |
| User list, first keyset page | 20 | 1,354 | 300 |
| Auth-events list, first page | 48 | 4,076 | 300 |
| Admin search, rare term | 18 | 73 | 300 |
| Admin search, common term (5 % of users) | 61 | 418 | 1,000 |
| Deep keyset page (middle of the tenant) | 11.5 | 11.8 | 300 |
| Refresh-token purge (rows) | 4.4 s (285,703) | 36.4 s (2,859,076) | |
| HOT-update ratio on `users` | 99.5 % (413 updates) | 98.4 % (247 updates) | |

### After the fixes: 1M users on a hosted runner

One run each on a GitHub-hosted runner, before (run 50607813171, 2026-12-20) and after (run 51760736866, 2026-12-25) DAT-024, DAT-027, DAT-028 and the other fixes of #202 and #207. Every step of the second run meets its target; three steps of the first did not.

| p95 (ms) | 2026-12-20 | 2026-12-25 | Target |
|---|---|---|---|
| Password login | 5,540 | 224 | 400 |
| Failed login | 12,170 | 142 | 400 |
| Refresh-token rotation, paced | 462 | 41 | 300 |
| Refresh, 50 chains at once | not measured | 763 | 2,000 |
| Introspect | 82 | 33 | 50 |
| `Authorize` (gRPC, 80 rps) | | 2.5 | 5 |
| OAuth `/authorize` / code exchange / userinfo | 7.5 / 11.4 / 2.4 | 155 / 173 / 25 | 300 / 300 / 50 |
| `client_credentials` | 85 | 115 | 150 |
| User list, first keyset page | | 38 | 300 |
| Auth-events list, first page | | 22 | 300 |
| Admin search, rare / common term | | 142 / 579 | 300 / 1,000 |
| Deep keyset page | 15 | 41 | 300 |

The refresh scenario changed between the runs (a paced rate and a burst instead of a closed loop), so its two figures are not one measurement repeated.

The regression check flagged `/authorize`, code exchange, userinfo, `client_credentials` and the deep page. For the first three the medians did not move (5.1 to 5.5 ms, 8.5 to 7.3 ms, 1.8 to 1.7 ms); only the slowest tenth did. That points at the runner or at background work after the purge rather than at the requests, but one run cannot tell.

A second run on the same code (run 51772758060, same day) settles it: the tail was the runner. Every step passes and the regression check is clean.

| p95 (ms) | First run | Second run |
|---|---|---|
| Password login / failed login | 224 / 142 | 103 / 64 |
| Refresh-token rotation, paced / 50 chains at once | 41 / 763 | 10.2 / 574 |
| Introspect | 33 | 5.0 |
| `Authorize` (gRPC, 80 rps) | 2.5 | 1.8 |
| OAuth `/authorize` / code exchange / userinfo | 155 / 173 / 25 | 12.1 / 14.7 / 3.8 |
| `client_credentials` | 115 | 70 |
| User list / auth-events list, first page | 38 / 22 | 19.6 / 8.3 |
| Admin search, rare / common term | 142 / 579 | 115 / 451 |
| Deep keyset page | 41 | 27.8 |

Sizes at 1M users (heap / indexes): `oauth_refresh_tokens` 5.65 GiB / 5.48 GiB (the token-hash unique index alone is 2.32 GiB), `auth_events` 0.65 / 1.76 GiB, `user_sessions` 0.72 / 0.75 GiB, `users` 253 / 426 MiB, `user_identities` 165 / 234 MiB, `profiles` 131 / 187 MiB. They are measured after the purge, which does not shrink files, so they include its dead space until `VACUUM FULL` or reuse. The step list, k6 summaries and the full report are in each run's `scale-report` artifact.

### Before and after the merged fixes

The "before" is the same job against a server built from the commit before the fix (the `app_ref` input; locally, 100k users, one run each): `aa462e3^` for IAM-034 (it also lacks DAT-023 and DAT-024, which came later), `20c73e1^` for DAT-023 and DAT-024 (it has IAM-034).

| Ticket | Measurement | Before | After |
|---|---|---|---|
| IAM-034 (decoded policy sets in process) | `Authorize` p95, 50 policies x 20 statements, 80 rps | 4.16 ms (`aa462e3^`) | 3.24 ms (`20c73e1^`), 2.57 ms (this branch). The two post-fix builds differ by 0.7 ms, which is the noise of a single run; the gain over `aa462e3^` is real but small at this rate. |
| DAT-023 (HOT login updates, `fillfactor` 90) | HOT-update ratio on `users` after the logins of the run | 0.24 % | 99.5 % at 100k, 98.4 % at 1M |
| | `users` heap at 100k | 23 MiB | 25 MiB (the 10 % free space) |
| | login p95 | 124 ms | 167 ms: not a change; the login is bcrypt-bound and a single run moves by this much |
| DAT-024 (index-backed search, capped totals, keyset) | rare-term search p95 | 263 ms | 17.7 ms |
| | common-term search p95 | 132 ms | 60.8 ms |
| | first page of the user list p95 | 52 ms | 20 ms |
| | deep page | not comparable: the `cursor` parameter did not exist, the request returned the first page (56 ms) | 11.5 ms (11.8 ms at 1M) |
| DAT-022 (revoked rows pruned after the reuse window) | rows the purge removes | not measurable: no build before the fix in this clone | 859,073 of the 20M seeded tokens (4.3 %) are revoked rows older than the 24 h window that the old purge kept until they expired (up to 20 days here); the one purge removed 2.86M rows in 36 s |

DAT-022's *row count bounded after N rotations* test is not covered: the seed assumes a revoked share (5 %), it does not rotate, so the 4.3 % is a property of the seeded data, not a measured churn.

### Findings

The first runs found these; none is fixed here.

1. **The refresh grant can wedge the server pool.** `RunInTx` in the refresh grant (`oauth/service_token.go`) holds a connection and reads through `ctx` (a second connection) while inside the closure. With the pool at 25 (`DB_MAX_OPEN_CONNS`), 25 concurrent refreshes hold every connection and wait for another one: requests answer after the 30 s client timeout and the rest of the server queues behind them. Seen with 50 refresh chains on an empty database (`pg_stat_activity`: 25 connections `idle in transaction` after `UPDATE oauth_refresh_tokens SET is_revoked`).
2. **The auth-events list counts the tenant exactly.** `SELECT count(*) FROM auth_events WHERE tenant_id = ?` (5M rows at 1M users) took seconds on every list call (hundreds of slow-query log lines in the 1M runs); DAT-024 capped the users count only. It is the main cost in the auth-events p95 above and, running beside the login in `auth_load.js`, also in the login p95 at 1M.
3. **The first page of the user list costs 0.6-1.2 s at 1M users** (capped count and the page, both through `user_id IN (SELECT user_id FROM user_identities WHERE tenant_id = ?)`), against 20 ms at 100k; the keyset page after a cursor stays at 12 ms.
4. **Introspect p95 sits at its 50 ms threshold at 10x** (52 ms at 100k; 48 ms and 81 ms in two runs at 1M, so it is noise-bound).

Corrected 2026-12-24 (*Scale thresholds at 1M users*): the login p95 at 1M came from the username and email lookups walking `users_pkey`, not from item 2. Item 4 was the unbounded password hashing at the start of the code-flow scenario, not noise.

A first 1M run also showed refresh rotation failing outright: the seed took longer than the 30-minute idle timeout of the session the refresh chains hang off. `seed.py refresh` now mints the chains again after the bulk seed.

### Scale thresholds at 1M users (2026-12-24)

Runs 50607813171 (`main`, 20 refresh chains, before OAU-041) and 51516555982 (`scale-refresh-50`, 50 chains) failed seven thresholds. Each cause was found on a local copy of the job (same scripts, 1M users, a 4 vCPU / 16 GB VM) with `pg_stat_statements`, `pg_stat_activity` sampling and server CPU profiles, then confirmed in CI (run 51547577134, branch `perf-scale-thresholds`).

| p95 | `main` / 50 chains | After | Target | Cause | Fix |
|---|---|---|---|---|---|
| login | 12.17 s / 5.92 s | 136 ms | 400 ms | The username and email lookups used GORM `First`, whose `ORDER BY user_id LIMIT 1` let the planner walk `users_pkey` and filter all 1.1M users (0.3 s idle, 1.3 s and 3.1 s mean under load) instead of probing `uq_users_tenant_username` / `uq_users_tenant_email` (0.08 ms). Postgres was CPU-bound on it for the whole run. | `Take` (the match is unique per tenant) |
| login_failure | 5.54 s / 14.28 s | 70 ms | 400 ms | The same, twice: an unknown identifier with an `@` tries both lookups. | the same |
| user_list | 2.2 s / 3.21 s | 30 ms | 300 ms | Queued behind the login scans (its own queries: 1.3 ms and 0.1 ms in `pg_stat_statements`). | the same |
| auth_events_list | 5.82 s / 1.57 s | 18 ms | 300 ms | The same (DAT-025 had already capped the count). | the same |
| introspect | 82 ms / 70 ms | 8 ms | 50 ms | The 50 code-flow VUs sign in at once: 50 unbounded argon2id hashes (64 MiB, 4 lanes each: 200 goroutines, 3.2 GB) took the CPUs from every other request for about 1.5 s. Median 1.8 ms, max 2.2 s. | Hashing bounded to GOMAXPROCS threads; a sign-in past 5 s of waiting is shed with 503 |
| client_credentials | 85 ms / 272 ms | 117 ms | 150 ms | Its tail is the refresh burst that overlaps it (median 7 ms). | the refresh changes |
| refresh | 462 ms / 886 ms | 787 ms back-to-back | 300 ms | 30 round trips per refresh, six of them the same `security_settings` row; and the scenario, a closed loop (below). | One settings read per grant; the paced scenario |

`client_credentials` already passed on `main`; it failed with 50 back-to-back chains. Introspect's 82 ms came with the unbounded hashing; the shed path never triggered in the runs.

#### Refresh at 50 chains

A refresh costs about 8 ms of CPU on this runner: 4.6 ms in the server (two RSA signatures are about a third of it), 2.8 ms in Postgres and the rest in nginx and the kernel. It takes 25 database round trips after the settings fix (30 before). Throughput saturates near 300 a second in short bursts and 455 a second sustained. Measured locally, each chain refreshing 5 times back to back:

| Chains | 1 | 5 | 10 | 20 | 30 | 50 |
|---|---|---|---|---|---|---|
| median | 7 ms | 13 ms | 28 ms | 48 ms | 78 ms | 140 ms |
| p95 | 9 ms | 58 ms | 74 ms | 171 ms | 191 ms | 236 ms |
| refreshes/s | 124 | 214 | 265 | 264 | 289 | 306 |

The median grows with the number of chains while throughput stays flat: by Little's law the latency is chains / throughput, a measure of the queue. On the CI runner, about 1.5x slower and shared with the other scenarios, 50 chains gave 886 ms before the settings fix and 787 ms after it, with the median at 349 ms and 284 ms. The 300 ms target therefore applies at the scale rate (50 refreshes a second, paced), and the burst keeps the concurrency check with its own bound. Locally the paced p95 is 20-21 ms and the burst p95 419-533 ms. The remaining per-refresh cost is DAT-028.

### Run it

```bash
docker build -t maintainerd-auth:ci .
export COMPOSE_FILE=compose.yml:compose.scale.yml   # relative to tests/load/stack
tests/load/stack/up.sh
SCALE=100000 OTHER_USERS=10000 CHUNK=50000 tests/load/stack/scale-seed.sh   # or the default 1,000,000
tests/load/stack/scale-run.sh                                                # report in tests/load/stack/.run/results/
python3 -I -m unittest discover -s tests/load/stack -p 'test_*.py'          # the report script's tests
docker compose -f tests/load/stack/compose.yml -f tests/load/stack/compose.scale.yml down -v
```

Needs `jq`, `ghz` and `grpcurl` on `PATH` (as §7). On GitHub: *Actions, Scale baseline, Run workflow* (`scale`, `app_ref` for a before/after build, `runner`).
