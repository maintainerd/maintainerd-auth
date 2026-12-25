# OAU-040: The token endpoint's per-client budget (600 a minute) and per-IP failure budget are hard-coded

| Field | Value |
|---|---|
| Status | ✅ Done (the optional per-client override is not built) |
| Type | Performance · Configuration |
| Severity | Medium |
| Confidence | Confirmed — observed as 429 under the CI load smoke (TST-026, Fix 2026-12-07) |
| Mode | Both |
| Component | `internal/server/router.go:267` (`OAuthTokenRateLimitMiddleware(rdb, 10, 600, time.Minute)`), `internal/platform/middleware/rate_limit_oauth_token.go` |
| Standard | RFC 6749 §5.2 (429 + Retry-After is correct); project rule "configurable defaults over hard-coded limits" (`docs/contributing/working-on-the-backlog.md`) |
| Found | Nightly load smoke, 2026-12-07 |

## Summary
OAU-008 replaced the credential-stuffing IP limit on `/oauth/token` and `/oauth/introspect` with a per-client bucket (successful responses) and a per-IP bucket (failed requests). The sizes are literals: 600 successful responses per client per minute (10 rps) and 10 failures per IP per minute. A confidential backend that exchanges codes for all of its users, or an m2m client that fetches tokens per job, is throttled at 10 rps with no operator setting, and per tenant or per client overrides do not exist. Auth0, Okta and Cognito publish per-client token quotas and let them be raised.

## Evidence
CI stack, `tests/load/oauth_load.js` at the case 1 smoke rate of 20 rps from one m2m client: 207 of 822 responses were `429` (`client exceeded token request limit`), while 40 concurrent requests from the same client all succeeded. The code + PKCE scenario (`oauth_code_introspect_load.js`, 5 closed-loop VUs on one public client) hit the same limit at ~80 exchanges/s: 85 % of redemptions answered 429. The nightly smoke now runs at 5 rps per client to stay under the budget. TST-026 case 1 (500 rps from one client) is refused by design.

## Recommended fix
- Make both sizes configuration (`OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE`, `OAUTH_TOKEN_FAIL_RATE_PER_MINUTE`), defaulting to today's values.
- Optionally a per-client override (column or client config, e.g. `token_rate_limit_per_minute`) for high-volume backends, capped by the instance setting.
Preserved behaviour: the success-only client bucket (a victim's public client_id cannot be exhausted by others), the failure-only IP bucket, separate buckets per endpoint, RFC 6749 JSON error with Retry-After, fail-open on a Redis error.

## Acceptance criteria
- [x] The two budgets are read from configuration and documented in the operator runbook.
- [x] A per-client override, if added, cannot exceed the instance setting. (None was added.)

## Tests to add
- `internal/platform/middleware/rate_limit_oauth_token_test.go`: configured size honoured; override applied.

## Related
OAU-008, OAU-039, TST-026 (case 1), IAM-030 (the same pattern on gRPC).

## Fix 2026-12-17
- `OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE` (default 600) and `OAUTH_TOKEN_FAIL_RATE_PER_MINUTE` (default 10) are read in `internal/platform/config/config.go` and passed to `OAuthTokenRateLimitMiddleware` in `internal/server/router.go`. A value below 1 falls back to the default. Documented in `docs/contributing/environment-variables.md`.
- The optional per-client override is not built; it needs a client column and a migration edit.
- Tests: `TestInit` subtest "token endpoint budgets default, configure and reject non-positive values"; the middleware tests already cover configured sizes.

## Fix 2026-12-25
The operator runbook documents both budgets (Scaling, "Token endpoint budgets"), which the first criterion asked for. A per-client override was optional and no deployment has asked for one; file a ticket if one does.
