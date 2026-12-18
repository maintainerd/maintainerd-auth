# Load Testing & Scale Validation

Validates that the scalability design (cleanup runners, hot-path indexes, keyset pagination, `auth_events` monthly partitioning) holds at **1M+ users**. The query-plan check runs nightly (step 3); a short **smoke** of every k6 script and the PDP benchmark runs nightly against a stack started inside the job ([§7](#7-nightly-smoke-ci-stack)); the full k6 run is a **manual pre-release gate** against a throwaway database.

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

