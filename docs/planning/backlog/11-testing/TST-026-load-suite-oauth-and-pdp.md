# TST-026: The k6 load script does not exercise OAuth or the PDP, treats 401 as success, and is not in CI

| Field | Value |
|---|---|
| Status | 🟨 Partial (left: the full run at 500 rps on release hardware, with its results in the release notes) |
| Type | Test harness · CI gate |
| Severity | Low |
| Tier | Load |
| Component | `tests/load/auth_load.js`, `tests/load/seed_load_data.sql`, `docs/operations/load-testing.md`; endpoints `/oauth/token`, `/.well-known/jwks.json`, `/oauth/introspect`, `/oauth/userinfo`, gRPC `AuthorizationService` |

## Summary
The token endpoint and the PDP are the hot paths of an authorization server. They are also where performance and security interact:
- bcrypt and argon2 cost;
- JWKS caching;
- per-IP limits;
- Redis denylist lookups on every request.

The existing k6 script hits login, user list and auth-events only. Its login check accepts **200 or 401** as success, so a fully broken login still passes. It also references two docs that do not exist. It is a manual pre-release step.

## Current state
- `tests/load/auth_load.js` (83 lines): `POST /api/v1/login`, `GET /api/v1/users?limit=50`, `GET /api/v1/auth-events?limit=50`; ramping to 200 VUs; p95 thresholds 400/300/300 ms. The login check accepts 200 or 401 (`:61`, per inventory).
- `seed_load_data.sql`: ~1M users and 5M auth events.
- `docs/operations/load-testing.md:3`: "manual pre-release gate, not part of CI".
- The script header references `tests/load/README.md` and `docs/documentations/observability/load-testing.md`; neither exists.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | `client_credentials` at 500 rps for 5 min | p95 < 150 ms, p99 < 400 ms, error < 0.1 %; **every** response is 200 with a verifiable JWT (sampled verification) | 🟨 Smoke nightly at 5 rps, 50 rps in the scale run (p95 70 to 115 ms); 500 rps in the full run |
| 2 | Refresh rotation under load (unique refresh credential per VU) | no `invalid_grant` false positives (no reuse detection triggered by races); rotation chain intact | ✅ Done (nightly smoke) |
| 3 | Auth code + PKCE, scripted (pre-minted codes via the test seam, or the browser module) | p95 within budget; no code redeemed twice | ✅ Done (nightly smoke) |
| 4 | JWKS and discovery at 2k rps | cached (`Cache-Control`), p95 < 20 ms | ✅ Done (nightly smoke at 50 rps; 2k rps in the full run) |
| 5 | Introspect and userinfo with the JTI denylist populated (100k entries in Redis) | p95 < 50 ms | ✅ Done (nightly smoke; introspect bounded by OAU-039) |
| 6 | gRPC PDP `Authorize` via `ghz` or xk6-grpc with realistic policy sets (50 docs × 20 statements) | p95 < 5 ms | ✅ Done (nightly smoke at 8 rps; 80 rps in the scale run, p95 1.8 to 2.6 ms) |
| 7 | Password login: success **and** failure, measured separately; checks require exactly the expected status | the success check requires 200; the failure check requires 401 | ✅ Done |
| 8 | Rate-limit behaviour: a single IP above the limit gets 429 + `Retry-After`, while distributed VUs below it are unaffected | — | ✅ Done (nightly smoke) |
| 9 | Nightly smoke (1 min, 20 VUs) on the TST-014 stack; the full run is release-blocking | — | ✅ Done (`dast.yml`) |

## Harness / tooling needed
- k6 with the `k6/experimental/browser` or `xk6-browser` module for case 3 (optional); `ghz` for gRPC; a seed script that creates OAuth clients and tokens.

## Done when
- [x] OAuth and PDP scenarios exist with strict checks
- [ ] The nightly smoke runs in CI; release notes include the full-run results
- [x] The missing docs referenced by the script are created or the references removed

## Related
TESTING-STRATEGY §3 (S6); TST-014.

## Fix 2026-11-28 (sweep 3)
- `tests/load/oauth_load.js` (new): case 1 client_credentials at 500 rps for 5 min (`SCENARIO=full`; 20 rps for 1 min by default) with p95 < 150 / p99 < 400 and a `checks` threshold > 99.9 % that every response is 200 with a JWT (5 % sampled claim check); case 2 per-VU refresh chains that must rotate every time (`checks == 1`); case 4 discovery + JWKS at 2k rps with p95 < 20 ms and a cacheability check; case 8 one IP over the login budget must see 429 with `Retry-After`.
- Case 7: `auth_load.js` login now requires exactly 200 for the real user, and measures a failure separately that must be exactly 401 (`checks{name:login} == 1`). The header's references to a missing README and `docs/documentations/...` now point at `docs/operations/load-testing.md`.
- Both scripts parse (`node --check`); not run (no k6 here).

Left open: cases 3 (auth code under load), 5 (introspect/userinfo with 100k denylist entries), 6 (gRPC PDP via ghz), 9 (nightly smoke on a deployed stack).

## Fix 2026-12-03
Not advanced: k6 and ghz are not available here and the remaining scenarios need a deployed stack. Plan unchanged from sweep 3.

## Fix 2026-12-05
- Case 3: `tests/load/oauth_code_introspect_load.js` scenario `code_pkce`: each VU signs in once, then per iteration authorizes with a fresh S256 challenge (`k6/crypto`), redeems the code with its verifier, and replays 5 % of the codes, which must answer `invalid_grant` (no code redeemed twice). Thresholds: authorize and token p95 < 300 ms, `checks{name:code_flow}` and `checks{name:code_replay}` == 1.
- Case 5: `tests/load/seed_jti_denylist.sh 100000` pipes 100k `jti:deny:` keys (the server's prefix, 1 h TTL) into Redis; the same k6 script calls userinfo with each freshly issued user token and introspects a fresh client_credentials token per iteration. Thresholds: introspect and userinfo p95 < 50 ms, readers checks > 99.9 %.
- Case 6: `tests/load/pdp_ghz.sh` seeds 50 policies × 20 statements on one service through the REST API (the one matching allow is the last statement of the last policy), proves with grpcurl that the benchmark request is allowed (ghz only sees status codes), then runs ghz at 200 rps for 30 s and fails on p95 ≥ 5 ms or any non-OK call.
- `docs/operations/load-testing.md` lists the three OAuth/PDP scripts and their thresholds.

Verified: `node --check` (as an ES module) and `bash -n`. Not run: no k6, ghz or deployed stack in this environment; the policy action names (`load:read:<d>x<s>`) are unverified against the policy validator.

**DB:** none

## Fix 2026-12-07
Case 9, and cases 3, 5 and 6 run for the first time. None needed a deployed stack: the **Load smoke (k6 + ghz)** job of `.github/workflows/dast.yml` (nightly and `workflow_dispatch`) builds the release image, starts it inside the job (`tests/load/stack/`: production mode, nginx TLS edge, Postgres 17 over TLS, Redis 7, gRPC over TLS, images pinned by digest), seeds it through the real API (`seed.py`: generated admin, users, SPA, m2m, IAM service, refresh chains) and runs `tests/load/stack/smoke.sh` with k6 2.4.0 (pinned image) and ghz 0.121.0 / grpcurl 1.9.3 (checksum-pinned).

**401 is no longer success.** `tests/load/lib.js` sets k6's expected statuses to 200/201/204, so `http_req_failed` counts a 401 (and every other error) as a failure; requests that expect an error (the wrong-password login, the code replay, the rate-limit probe) declare it. Every script has `http_req_failed: rate<0.01`, and `auth_load.js` now fails when nothing is configured instead of passing with zero requests.

**Other script changes:** each request carries its own `X-Forwarded-For` (198.18.0.0/15; the stack trusts the generator), because per-IP limits otherwise throttle a single generator; `auth_load.js` `SCENARIO=smoke` (3 it/s, up to 20 VUs, 1 min; a closed loop of 20 VUs only measured the password-hash queue: login p95 3.2 s); `oauth_load.js` runs one scenario per refresh chain (mapping chains by `__VU`, which k6 numbers across scenarios, let two VUs share a token, and the server rightly revoked the family); `pdp_ghz.sh` uses a permission the admin holds (anti-escalation refused the synthetic `load:read:*` actions) and takes `GHZ_RPS`, `GHZ_DURATION`, `GHZ_P95_MS`; `seed_jti_denylist.sh` takes `REDIS_CLI`.

Local run (4 vCPU, Docker), all steps pass:

| Step | Shape | Results | Thresholds |
|---|---|---|---|
| `auth_load.js` | 3 it/s, 1 min, 724 requests | login p95 128 ms, login failure 108 ms, user list 7 ms, auth events 7 ms; errors 0 % | 400 / 400 / 300 / 300 ms, checks 100 %, errors < 1 % |
| `oauth_load.js` | client_credentials 5/s, 5 refresh chains × 5, metadata 50/s, 429 probe; 3,339 requests | client_credentials p95 329 ms, refresh 141 ms, metadata 2.2 ms; every refresh rotated; 429 + Retry-After seen; errors 0 % | 600 / 300 / 100 ms, checks 100 % (cc > 99.9 %), errors < 1 % |
| denylist | 100,000 `jti:deny:` keys | — | — |
| `oauth_code_introspect_load.js` | code + PKCE 5/s with 5 % replay, introspect 5/s; 1,523 requests | authorize p95 84 ms, token 53 ms, userinfo 7.8 ms, introspect 353 ms; no code redeemed twice; errors 0 % | 300 / 300 / 50 / 600 ms, checks 100 %, errors < 1 % |
| `pdp_ghz.sh` | 50 policies × 20 statements, 8 rps × 30 s | p95 8.6 ms, every call OK | p95 < 20 ms |

Summaries (`<script>.json`, `pdp_ghz.log`, `summary.md`) are the `k6-summary` artifact; on `main`, a step that passed in the previous run and fails now opens or comments on the issue "Nightly load smoke regression". `docs/operations/load-testing.md` §7 documents the stack, shapes and thresholds.

**Findings** (all in `internal/**`, filed, not fixed here):
- **OAU-039**: every client-secret check is bcrypt-12, ~300 ms of CPU (client_credentials minimum 300 ms; at 20 rps p95 1.84 s). Case 1 (p95 < 150 ms at 500 rps) and case 5 introspect (< 50 ms) cannot pass; the smoke bounds both at 600 ms.
- **OAU-040**: the token endpoint allows one client 600 successful responses a minute, hard-coded: 25 % of a 20 rps client_credentials run and 85 % of a closed-loop code-flow run answered 429. The smoke stays at 5 rps per client.
- **IAM-030** (already filed; this run is its measured evidence): the gRPC budget of 600 calls a minute per service refused 5,400 of 6,000 `Authorize` calls at the case 6 rate of 200 rps. The smoke runs at 8 rps.
- **IAM-034**: one `Authorize` over 1,000 statements takes ~4.7 ms even idle and with no database work (5 transactions per 100 calls); each call reads the serialised policy set from Redis and decodes all of it. p95 8.6–10.8 ms against the 5 ms target; the smoke bounds it at 20 ms.

Smoke bounds wider than the case targets are marked in the scripts with the ticket that tightens them; `SCENARIO=full` keeps the case targets.

Not run in CI yet: every step ran locally against the stack; the first scheduled run is the real check (GitHub runner speed against the smoke bounds).

**Tests:** three full `smoke.sh` runs on fresh stacks (the last one all green, numbers above); k6 parses and runs every script; `shellcheck` on every shell script; `actionlint` 1.7.12.

**DB:** none

## Update 2026-12-26

The four blockers (OAU-039, OAU-040, IAM-030, IAM-034) are done. The smoke runs nightly, and the scale run (TST-030) meets the case 1 and 6 latency targets at 1M users: `client_credentials` p95 70 ms (target 150), `Authorize` p95 1.8 ms (target 5). What is left is the full run at 500 rps, a release step on hardware like production's.
