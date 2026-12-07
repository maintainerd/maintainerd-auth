# PLT-034: A Redis outage makes auth reject every bearer token it validates, and a cold Redis brings logged-out access tokens back to life

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `cmd/server/bootstrap.go`, `internal/platform/jwt/jwt.go`, `internal/platform/cache/cache.go`, `internal/authn/service_logout.go`, `docs/operations/operator-runbook.md` |
| Standard | ADR-0006 §3 (system-service availability); RFC 7009 (revocation must hold) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Every access-token validation in auth asks the JTI checker. The checker asks Redis first and returns its error without trying the database, and validation then fails. So while Redis is down, the PDP, the gRPC control plane, userinfo, introspection and every management call are refused, although Postgres holds the authoritative revocation list. Separately, a logout records the access token's JTI in Redis only, so a Redis restart without persistence revives every logged-out access token until it expires. The runbook calls a Redis failure an "acceptable degradation" of rate limits and the denylist, which is not what the code does.

## Evidence
- The checker: `if denied, err := application.Cache.IsJTIDenied(ctx, jti); denied || err != nil { return denied, err }` (`cmd/server/bootstrap.go:111-116`).
- Validation fails on a checker error (`internal/platform/jwt/jwt.go:1367-1374`).
- Logout writes Redis only: `return s.jtiDenylist.DenyJTI(ctx, jti, ttl)` (`internal/authn/service_logout.go:154`).
- Runbook: "Rate-limit counters and JTI denylist will be cold-started (acceptable degradation)" (`docs/operations/operator-runbook.md:164-168`).

## Impact / failure scenario
Redis is a cache, but losing it takes the platform's IAM down: every service that asks the PDP fails closed. Recovering it with an empty dataset quietly re-validates tokens users logged out.

## Root cause
The denylist was designed as a fast path. Its error path was made fail-closed for security without a fallback to the authoritative store.

## Recommended fix
- On a Redis error, fall back to `TokenRevocationRepo.IsRevokedByJTI` and serve the answer (secure and available). Log and count the fallback.
- Persist logout access-token revocations in the database revocation store too (one row per JTI until `exp`; the cleanup job already purges expired rows). Redis stays the fast path.
- Fix the runbook: state which checks fail open (abuse throttles), which fail closed (lockout, DPoP and assertion replay), and that token validation continues from Postgres.

## Acceptance criteria
- [ ] With Redis stopped, a valid access token passes validation and a revoked one is refused.
- [ ] After a Redis flush, an access token logged out before the flush is still refused.
- [ ] The runbook matches the code.

## Tests to add
- Integration test (`tests/integration`, real Postgres and Redis): stop Redis, call the PDP and introspection; flush Redis after logout, call userinfo.

## Related
PLT-021, IAM-030. ADR-0006 §3.

## Fix 2026-12-07
- `internal/oauth/jti_checker.go`: `NewJTIChecker` is the one revocation check behind `jwt.ValidateToken`, used by `cmd/server/bootstrap.go` and the integration harness. A Redis hit answers at once; a Redis miss **or error** asks `oauth_token_revocations` in Postgres. Both failing still fails closed. Every fallback increments `jti_denylist_fallbacks_total` (`internal/platform/telemetry`); a warning is logged at most once a minute.
- Logout (`internal/authn/service_logout.go`): the access-token revocation row in Postgres is no longer best-effort. Logout fails when Postgres cannot record it; a Redis write error alone does not fail it once Postgres holds the row. A tenant claim that does not resolve keeps the previous Redis-only behaviour, with a warning.
- The same durable write now covers the other two access-token revocations, which were Redis-only: RFC 7009 `/revoke` of an access token (reason `logout`, `revoked_by_client_id` set) and the token issued from a replayed authorization code (reason `security_event`). `NewOAuthTokenService` takes the `TokenRevocationService` as a constructor argument (`oauthTokenService.revokeAccessJTI`).
- `oauthTokenRevocationRepository.Revoke` is idempotent (`ON CONFLICT (jti) DO NOTHING`), so a double-submitted logout does not fail on the unique key.
- Runbook (`docs/operations/operator-runbook.md`, "Redis failure"): a table of what fails open (REST and token-endpoint throttles), what fails closed (login lockout, DPoP and client-assertion replay) and that token validation continues from Postgres.
- Tests: `TestJTIChecker` (miniredis up, flushed, stopped; Postgres failing too), `TestLoginService_Logout_RevocationIsDurable`, `TestRevokeAccessJTI`, `TestRecordJTIDenylistFallback`; `repository_conn_tx_test.go` pins the `ON CONFLICT` insert.
- Not done here: the integration test against real Postgres and Redis in `tests/integration` (no Docker in the environment that made this fix). The ADR-0006 §3 availability table still says "Not met"; it is being edited by another open PR and should be updated once both land.
