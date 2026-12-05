# TST-026: The k6 load script does not exercise OAuth or the PDP, treats 401 as success, and is not in CI

| Field | Value |
|---|---|
| Status | 🟨 Partial (cases 3, 5, 6, 9) |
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
| 1 | `client_credentials` at 500 rps for 5 min | p95 < 150 ms, p99 < 400 ms, error < 0.1 %; **every** response is 200 with a verifiable JWT (sampled verification) | ⬜ Todo |
| 2 | Refresh rotation under load (unique refresh credential per VU) | no `invalid_grant` false positives (no reuse detection triggered by races); rotation chain intact | ⬜ Todo |
| 3 | Auth code + PKCE, scripted (pre-minted codes via the test seam, or the browser module) | p95 within budget; no code redeemed twice | ⬜ Todo |
| 4 | JWKS and discovery at 2k rps | cached (`Cache-Control`), p95 < 20 ms | ⬜ Todo |
| 5 | Introspect and userinfo with the JTI denylist populated (100k entries in Redis) | p95 < 50 ms | ⬜ Todo |
| 6 | gRPC PDP `Authorize` via `ghz` or xk6-grpc with realistic policy sets (50 docs × 20 statements) | p95 < 5 ms | ⬜ Todo |
| 7 | Password login: success **and** failure, measured separately; checks require exactly the expected status | the success check requires 200; the failure check requires 401 | ⬜ Todo |
| 8 | Rate-limit behaviour: a single IP above the limit gets 429 + `Retry-After`, while distributed VUs below it are unaffected | — | ⬜ Todo |
| 9 | Nightly smoke (1 min, 20 VUs) on the TST-014 stack; the full run is release-blocking | — | ⬜ Todo |

## Harness / tooling needed
- k6 with the `k6/experimental/browser` or `xk6-browser` module for case 3 (optional); `ghz` for gRPC; a seed script that creates OAuth clients and tokens.

## Done when
- [ ] OAuth and PDP scenarios exist with strict checks
- [ ] The nightly smoke runs in CI; release notes include the full-run results
- [ ] The missing docs referenced by the script are created or the references removed

## Related
TESTING-STRATEGY §3 (S6); TST-014.

## Fix 2026-11-28 (sweep 3)
- `tests/load/oauth_load.js` (new): case 1 client_credentials at 500 rps for 5 min (`SCENARIO=full`; 20 rps for 1 min by default) with p95 < 150 / p99 < 400 and a `checks` threshold > 99.9 % that every response is 200 with a JWT (5 % sampled claim check); case 2 per-VU refresh chains that must rotate every time (`checks == 1`); case 4 discovery + JWKS at 2k rps with p95 < 20 ms and a cacheability check; case 8 one IP over the login budget must see 429 with `Retry-After`.
- Case 7: `auth_load.js` login now requires exactly 200 for the real user, and measures a failure separately that must be exactly 401 (`checks{name:login} == 1`). The header's references to a missing README and `docs/documentations/...` now point at `docs/operations/load-testing.md`.
- Both scripts parse (`node --check`); not run (no k6 here).

Left open: cases 3 (auth code under load), 5 (introspect/userinfo with 100k denylist entries), 6 (gRPC PDP via ghz), 9 (nightly smoke on a deployed stack).

## Fix 2026-12-03
Not advanced: k6 and ghz are not available here and the remaining scenarios need a deployed stack. Plan unchanged from sweep 3.
