# TST-001: Account lockout gate is never exercised; tests pin a login enumeration oracle

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit · Integration |
| Component | `internal/authn` (`service_login.go`, `repository_user_lockout.go`, `service_magic_link.go`, `handler_magic_link.go`), `internal/platform/security` |

## Summary
The lockout gate in `LoginPublic` returns "account is temporarily locked" when the lockout store reports a lock (`service_login.go:1453`). No test ever drives that branch. Deleting it, inverting it, or breaking `IsLocked` would ship green, and brute-force protection would silently disappear.

The repository that implements the lock (`RecordFailure` with `SELECT … FOR UPDATE`, escalation, and expiry) is 0 % covered.

Separately, the magic-link tests assert that an unknown email returns "no account found with that email address". That **pins an account-enumeration oracle** on an unauthenticated endpoint, while the forgot-password flow goes out of its way (with a timing test) to avoid exactly that.

## Current state
- `service_login_lockout_test.go:19,28`: `mockLockoutRepo.isLockedResponse` exists but is never set to `true` by any test. `grep -rn "temporarily locked" internal --include='*_test.go'` returns nothing.
- `service_login_lockout_test.go:40-112` tests only `recordLockoutFailure` notification and `clearLockout`.
- `service_login.go:1449-1451`: `IsLocked` error → `return nil` (**fails open**). No test pins or challenges this.
- `service_login.go:227,262`: the lockout key is the raw `usernameOrEmail`, with no visible normalisation in `LoginPublic`. No test checks case or whitespace variants.
- `repository_user_lockout.go:27,61,157,173`: `IsLocked`, `RecordFailure`, `ClearLockout` and `ResetExpiredLockouts` are all 0 %.
- `TestLoginPublic_UserNotFound` (`service_login_test.go:1266`) asserts "invalid credentials" but never compares it to the wrong-password response (status, body, timing).
- `handler_magic_link_test.go:137-147` and `service_magic_link_test.go:153-183` assert the body contains "no account found with that email address". Meanwhile `service_magic_link_test.go:186` says "user inactive returns generic success". The two outcomes are distinguishable.
- `service_forgot_password_timing_test.go:48` is the only anti-enumeration test. It is wall-clock based and asserts skew < 150 ms (see TST-027).

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Given lockout enabled and `IsLocked=true`, when `LoginPublic` is called with the **correct** password, then it is rejected | error is the lockout error; **no token minted**; password never verified (spy on hasher); no session created; `recordLockoutFailure` not called again | ⬜ Todo |
| 2 | Given lockout enabled and `IsLocked=true`, when the HTTP handler is called | 429 (or the agreed status) with `Retry-After`; body does not disclose whether the password was right | ⬜ Todo |
| 3 | Given `IsLocked` returns an error | **decide and pin**: fail closed (503/locked) or fail open, logged. The test must assert the chosen behaviour and that an auth event or metric is emitted | ⬜ Todo |
| 4 | Given lockout disabled in tenant policy and `IsLocked=true` | login proceeds (proves the policy switch, not the store, decides) | ⬜ Todo |
| 5 | Given N−1 failures then a success | `clearLockout` is called only when `reset_count_on_success` is set (exists); the counter row is reset (integration) | 🟨 Partial |
| 6 | Given failures for `Alice@X.com`, ` alice@x.com ` and `ALICE@x.com` | all share one lockout bucket (normalisation); the account locks at threshold N | ⬜ Todo |
| 7 | Given tenant A locks `bob`, when `bob` logs in on tenant B | not locked (key includes tenant) | ⬜ Todo |
| 8 | Integration: 2N concurrent wrong-password attempts (real Postgres) | exactly one transition to locked (`JustLocked` once); attempts counter == 2N; the `FOR UPDATE` path does not deadlock | ⬜ Todo |
| 9 | Integration: escalation (level 1 → 2 → capped at `max_lockout_duration`) against real rows; `ResetExpiredLockouts` clears only expired | row states and `locked_until` | ⬜ Todo |
| 10 | Enumeration: unknown user vs wrong password vs inactive user vs locked user on `/login` | identical status, body `message` and error code; response time within the floor (fake clock, see TST-027) | ⬜ Todo |
| 11 | Enumeration: magic-link send for an unknown email | **replace the current pin**: generic success, identical to known-user success, unless the product explicitly accepts the oracle (then document it in `docs/features/authentication.md` and keep the test) | ⬜ Todo |
| 12 | Enumeration: SMS login, registration "email taken" and forgot-password responses | document and pin each endpoint's enumeration stance in a table-driven test | ⬜ Todo |

## Harness / tooling needed
- Unit: extend `mockLockoutRepo` with `isLockedErr` and a call recorder; add a password-hasher spy.
- Integration: TST-011 harness (real Postgres) for cases 8–9.
- Fake clock (TST-027) for case 10.

## Done when
- [ ] Deleting `service_login.go:1453-1455` makes at least one unit test fail
- [ ] The behaviour on a lockout-store error is a documented, tested decision
- [ ] `repository_user_lockout.go` is ≥ 90 % covered by integration tests against Postgres
- [ ] Every credential endpoint has an asserted enumeration stance; the magic-link pin is either removed or explicitly documented

## Related
SECURITY-TEST-MATRIX rows 18–19; guard-mutation row 1; TST-011, TST-027.

## Re-audit 2026-11-28
Confirmed by measurement, not just reading. With `service_login.go:1453` changed to `if false && locked` (mutated copy via `go test -overlay`, real repo untouched), `./internal/authn/` and `./internal/server/` both stay green. Lockout repo and notify paths are tested (`repository_user_lockout_test.go:39-135`, `service_login_lockout_test.go:40-94`); the deny branch is not.

## Fix 2026-11-28
Tests only. Re-measured on HEAD: the lockout deny branch (M35, `checkLockout`'s `if locked`) is now killed by `TestLoginPublic_LockoutBudgetSharedAcrossUsernameAndEmail`, which AUN-013 added. That test only reaches the lock through the per-account key, though. Disabling just the pre-lookup gate on the identifier as typed (`service_login.go` first `checkLockout` call) survived.

Added `internal/authn/service_login_lockout_gate_test.go`:
- `TestLoginPublic_LockedIdentifierRefusedBeforePasswordCheck` (case 1): a locked identifier with the CORRECT password is refused with "temporarily locked", before any transaction is opened (sqlmock has no Begin), and nothing more is recorded against it. Kills the typed-identifier gate mutant (M35b).

Left open (Partial):
- Case 2: handler status / `Retry-After`.
- Case 3: the `IsLocked` error still fails open (`checkLockout` returns nil). This is an owner decision, so it is not pinned.
- Cases 4, 6, 7, 10–12: policy switch, normalisation, per-tenant key, enumeration stance.
- Cases 8–9 need the real-Postgres harness (TST-011).

## Fix 2026-11-28
On real Postgres (TST-011 harness), `TestLockoutRecordFailure_ConcurrentAttemptsLockOnce` covers:
- Case 8: 10 concurrent wrong-password failures (threshold 5) give exactly one `JustLocked`, `failed_count` = 10, and no error or deadlock on `FOR UPDATE`.
- Case 7: the same identifier is not locked in another tenant.
- `ClearLockout` unlocks.

`repository_user_lockout.go` `IsLocked`, `RecordFailure` and `ClearLockout` now run against Postgres.

Case 6 note: normalisation is handled by the per-account key. Once the account resolves, `lockoutUserKey(user.UserID)` is checked and charged (`service_login.go:366`), so case and whitespace variants that resolve to one user share one budget (AUN-013's test).

Left open: cases 2, 3 (owner decision), 4, 9 (escalation and `ResetExpiredLockouts`), 10–12.

## Fix 2026-11-28 (sweep 3)
Tests only. At the e2e tier, on the real public login route with Redis and Postgres (`tests/e2e/web_surface_test.go`, `TestLoginAbuse_LockoutAndIPLimit`):
- Case 2/4 (behavioural): repeated wrong passwords on a real user lock the account ("locked" in the response), and the CORRECT password is then refused too.
- Case 9 (IP side): one client IP over the credential budget gets 429 with `Retry-After`, and another IP still signs in.
Each e2e test is its own client IP (X-Forwarded-For through a trusted loopback hop), so budgets do not leak between tests.

Left open: case 3 (`IsLocked` error fails open: owner decision), case 9's escalation and `ResetExpiredLockouts` on Postgres, cases 10–12 (enumeration stance of magic link).

## Fix 2026-12-03
Tests only.
- Case 9 (Postgres, `tests/integration/repository/lockout_escalation_test.go`): `TestLockout_ProgressiveEscalationIsCapped` — with base 1 min and max 3 min, each lock inside the progression window raises `lockout_level` 1→2→3→4 and `locked_until` is 1, 2, 3, 3 minutes out (capped), a timed lock (`locked = false`); after `progression_reset` the level restarts at 1. `TestLockout_ResetExpiredLockoutsClearsOnlyExpired` — the sweeper clears an expired timed lock (count and expiry reset, level kept), leaves a running timed lock, and leaves a permanent (`auto_unlock=false`) lock even with a past `locked_until`.
- Cases 10–12 (`tests/e2e/enumeration_test.go` `TestEnumeration_Stance`, real routes): wrong password, unknown user and inactive user with a wrong password give the same status and body on `/login`; only the correct password learns "account is not active" (accepted: it proves ownership). Forgot-password (known vs unknown email) and SMS sign-in (known vs unknown phone) answer identically. Registration is pinned as an accepted exception: a taken email gets a generic 409 that names no field, a taken username is named (usernames are chosen public handles), a fresh pair gets 201. Timing equality is not asserted here (needs the clock seam, TST-027).
- Case 11: the magic-link stance (generic success for unknown and inactive) is pinned at unit level by `TestSendMagicLink` (AUN-006). The e2e subtest is skipped because of the bug below.

**Real bug found (not fixed), pinned by the skipped subtest "case 11: magic link answers the same…":** magic-link sign-in can never be enabled. `app.toAuthnClient` (`internal/app/adapters_authn_client_models.go`) copies `AllowRegistration` but not `AllowMagicLink`, so `authn.Client.AllowMagicLink` is always false and `POST /api/v1/magic-link/send` answers 403 "magic-link sign-in is not enabled for this application" for every client, including one with `allow_magic_link = true`. Fix: add `AllowMagicLink: c.AllowMagicLink != nil && *c.AllowMagicLink` to `toAuthnClient`.

**Owner action (case 3):** `checkLockout` still fails open when `IsLocked` returns an error. Decide fail-open (availability) or fail-closed (refuse sign-in while the lockout store is down), then pin it with a unit test that also asserts the auth event or metric. Not pinned here because either choice is a product decision.

## Fix 2026-12-04
Commit `fix(app): copy AllowMagicLink and Tenant in toAuthnClient`. `toAuthnClient` dropped `AllowMagicLink` (magic-link sign-in refused for every client) and the preloaded `Tenant` (the login token realm fell back to `tenant:<id>` on read paths without a preloaded IdP tenant). Both are copied; no other field is dropped.
- Tests: `TestToAuthnClientCopiesPolicyFields` (fails without the fix); e2e "case 11: magic link answers the same for known, unknown and inactive" is no longer skipped.
