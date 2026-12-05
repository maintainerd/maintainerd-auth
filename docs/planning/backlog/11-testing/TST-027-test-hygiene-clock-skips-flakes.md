# TST-027: Test hygiene: wall-clock dependence, a permanent skip, a timing-flaky test, conditional and status-only assertions

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test quality |
| Severity | Low |
| Tier | Unit |
| Component | Repo-wide; examples in `internal/authn`, `internal/oauth`, `internal/invite`, `internal/platform/dpop`, `tests/**` |

## Summary
These do not leave a single control untested. They do make the suite less trustworthy (flakes get retried and then ignored) and less sensitive (assertions too weak to catch regressions). Fixing them is a prerequisite for meaningful mutation testing (TST-020).

## Current state
| Pattern | Count / example | Evidence |
|---|---|---|
| Wall-clock dependence | 565 `time.Now()` in tests; **0** injected clocks in source | grep. Boundary tests (leeway, TTL, grace windows) are impossible without a clock seam |
| Timing-based assertion | forgot-password timing: asserts `skew < 150ms` using real SMTP-delay simulation (`time.Sleep(2s)`) | `authn/service_forgot_password_timing_test.go:48-118`. Flaky under `-race` on shared CI runners |
| `time.Sleep` for goroutine shutdown | `nonce_test.go` sleeps 10 ms after `Stop()` | `platform/dpop/nonce_test.go:16,54,61` |
| Permanent skip | `TestSendVerificationEmail_OTPError`: `t.Skip("crypto/rand.Reader replacement causes panic…")` | `authn/service_email_verification_test.go:499` |
| Environment-dependent skips | gRPC port busy; `MAINTAINERD_DEV_LOG_OTP`; `MIGCHECK_DSN` | `server/grpc_interceptors_test.go:561,578`; `security/otp_logging_test.go:12`; `runner/migcheck_fresh_test.go:55` |
| Conditional assertion | `if oerr != nil { assert.NotContains… }` | `oauth/service_token_test.go:239-242` |
| Status-only success tests and mocks ignoring the tenant | `TestInviteHandler_Send_Success` | `invite/handler_invite_test.go:63-76` |
| Side-effect-blind tests | reuse and replay tests assert only the error text | `oauth/service_token_test.go:330-357,860-886` |
| Source-text "tests" | `fs.readFileSync` + regex on `client.ts` | `web/console/src/services/api/client.reauth.test.ts:44,54,76,82` |
| Misnamed test | "without X-Session-ID passes through" asserts 401 | `tests/integration/middleware/auth_chain_test.go:164-169` |
| Unchecked errors in tiers | `go vet`: 17× "using resp before checking for errors" | `tests/integration/middleware/*`, `tests/e2e/*` |
| Duplicate helpers | `newMockGormDB` / `newMockDB` re-declared per package | e.g. `tests/integration/repository/tenant_test.go:19`, `user_test.go:31` |

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Introduce `internal/platform/clock` (`Now()`; `Fake` with `Advance`), injected into jwt (via `jwtlib.WithTimeFunc`), oauth (code, refresh, PAR, device and CIBA expiry, reuse grace), mfa (TOTP step, OTP expiry), authn (lockout, reset expiry, forgot-password floor) and middleware (`RequireStepUp`) | boundary tests at T−1 s / T / T+1 s become possible and deterministic | ⬜ Todo |
| 2 | Rewrite the forgot-password timing test on the fake clock: assert the floor is *awaited* (the clock advanced ≥ floor) rather than measuring wall time | — | ⬜ Todo |
| 3 | Replace `time.Sleep` in `nonce_test.go` with a `Stop()` that blocks until the GC goroutine exits (a `done` channel) | — | ⬜ Todo |
| 4 | Un-skip `TestSendVerificationEmail_OTPError` by injecting an OTP generator function instead of swapping `crypto/rand.Reader` | — | ⬜ Todo |
| 5 | Make the gRPC listen tests use `:0` (ephemeral port) so they never skip | — | ⬜ Todo |
| 6 | Lint rule: forbid `if err != nil { assert… }` and `if oerr != nil { assert… }` conditional-assertion shapes in `_test.go` (semgrep) | — | ⬜ Todo |
| 7 | Handler-test helper `assertEnvelope(t, rr, status, wantData)` used by success tests (status + headers + body); migrate the status-only success tests in the invite, webhook and notifier packages first | — | ⬜ Todo |
| 8 | Add `t.Parallel()` to pure unit tests where safe (20 today), and run `-shuffle=on` (TST-023) | — | ⬜ Todo |

## Harness / tooling needed
- `internal/platform/clock`; semgrep rule; shared test helpers in an `internal/testutil` package (test-only build).

## Done when
- [ ] Zero unconditional `t.Skip`
- [ ] No test asserts wall-clock durations
- [ ] The clock seam is used by all TTL/expiry boundary tests in TST-002, TST-007, TST-009 and TST-010

## Related
TST-002, TST-007, TST-020, TST-023.

## Fix 2026-11-28 (sweep 3)
- Case 4: `TestSendVerificationEmail_OTPError` is un-skipped. It injects a failing generator through the existing `generateEmailVerificationOTP` seam (no `crypto/rand.Reader` swap) and asserts the error, rollback and that no token row is written. Zero unconditional `t.Skip` remain except the four BUG pins added this sweep (two unit, two e2e).
- Case 5: the gRPC "port busy" skips no longer exist on HEAD.
- Case 6: the conditional-assertion shape is a Semgrep WARNING rule (`maintainerd-conditional-assertion`).
- Case 8: shuffled unit tier runs nightly.

Left open: case 1 (clock seam: production code), 2 (forgot-password timing test on a fake clock: needs the seam), 3 (`nonce_test.go` sleep: needs a blocking `Stop()` in production code), 7 (`assertEnvelope` helper migration).

## Fix 2026-12-03
Not advanced. Cases 1–3 need production code (a `platform/clock` seam and a blocking `NonceManager.Stop()`), outside a tests-only pass. Case 7 (`assertEnvelope` helper migration) is mechanical and can follow the e2e `response.decode` pattern.

## Fix 2026-12-04
- Case 2: `internal/authn/service_forgot_password.go` `padToMinDuration` reads its clock through `forgotPasswordSince` / `forgotPasswordSleep` (package vars, default `time.Since` / `time.Sleep`). `TestForgotPasswordService_SendPasswordResetEmail_TimingDoesNotRevealExistence` now fakes them: the unknown- and known-address paths must each sleep exactly `floor − work`, and the known-address path must answer while the SMTP stub is still blocked (a channel, not a 2 s sleep). No wall time is measured, so it cannot flake under `-race`, and it runs in ~0 ms instead of 2 s.
- Case 3: obsolete. The in-memory DPoP nonce manager with a GC goroutine is gone (`internal/platform/dpop/nonce_store.go` is store-backed); no `time.Sleep` remains in the dpop tests.
- Case 7: new `internal/platform/response/resptest` `AssertEnvelope(t, rr, status, wantData)` (status, `application/json`, `Cache-Control: no-store`, `success=true`, data compared as JSON). Migrated `TestInviteHandler_Send_Success` (also asserts tenant, email and inviter, and that nothing about the invite is echoed), `TestWebhookEndpointHandler_Create_Success` (full DTO: secret returned once, no tenant id), `TestSMSConfigHandler_Update_Success` (full DTO; auth token never echoed).

**Tests:** unit `./internal/authn ./internal/invite ./internal/webhook ./internal/notifier ./tests/arch`.

**DB:** none

## Fix 2026-12-05
Case 1: new `internal/platform/clock` (`Clock`, `Real`, `Fake` with `Set`/`Advance`, nil-safe `clock.Now(c)`). `app.NewApp` builds one `clock.Real{}` and injects it through constructors and deps structs (no package globals, no new setters):
- jwt: `Minter{Clock}` and a `Clock` field on `AccessTokenOptions`, `RefreshTokenOptions`, `IDTokenParams` stamp iat/nbf/exp/auth_time; new `jwt.Validator{Clock}` (`ValidateToken`, `ValidateAccessToken`) validates through `jwtlib.WithTimeFunc`. The package-level `Validate*` functions are the zero `Validator` (wall clock).
- oauth: the token, authorize, PAR, device and CIBA services take `clk` after `db`; code, refresh, PAR, device, CIBA, consent-challenge and authorize-request expiry, the refresh reuse grace window, the family absolute end, slow-down polling and `max_age` read it. Model `IsExpired()` became `IsExpired(now)` (and refresh `IsActive(now)`).
- mfa: `NewMFAService(db, clk, …)`: TOTP step window, SMS/email OTP expiry, trusted devices, step-up elevation.
- authn: `LoginServiceDeps.Clock` (password/temporary-password expiry, MFA challenge deadline, login timestamps), `NewSessionService(clk, …)` (session expiry), `NewResetPasswordService(db, clk, …)` (reset-link expiry), `NewUserLockoutRepository(db, clk)` (lock windows).
- middleware: `RequireStepUpAt(clk)`; `StepUpIsFresh(claims, ttl, now)` takes the time explicitly (gRPC interceptor, cross-tenant gate, MFA handler, authorize pass theirs).

Boundary tests on the fake clock (T-1s / T / T+1s, no sleeps): `TestValidator_ExpiryBoundaryOnTheInjectedClock`, `TestRefreshAndIDTokens_UseTheOptionsClock` (jwt); `TestRequireStepUpAt_FreshnessBoundary` (middleware); `TestMFAService_VerifyTOTP_StepWindowOnTheInjectedClock` (mfa); `TestOAuthModelExpiryAndActiveStates` (rewritten for every oauth model), `TestOAuthTokenService_RefreshExpiryBoundaryOnTheInjectedClock`, `TestOAuthPARService_RequestURIExpiryBoundaryOnTheInjectedClock` (oauth); `TestResetPasswordService_ExpiryBoundaryOnTheInjectedClock` (authn); `TestFake`, `TestFake_ConcurrentAdvance`, `TestNow` (clock). `docs/contributing/testing.md` names the seam.

Still on the wall clock (deliberately, documented here): repository SQL predicates (`expires_at > now`), the step-up/login-MFA challenge JWTs, Redis denylist TTLs, rate limiters, the broker session and account-link models, and the forgot-password timing floor (already faked through its own seam, case 2). Production routes still mount `RequireStepUp` (wall clock); `RequireStepUpAt` is the seam.

**Tests:** unit `./internal/platform/clock ./internal/platform/jwt ./internal/platform/middleware ./internal/mfa ./internal/oauth ./internal/authn ./internal/app ./internal/server ./cmd/server ./tests/arch`; integration `-run 'TestLockoutRecordFailure_ConcurrentAttemptsLockOnce|TestLockout_ProgressiveEscalationIsCapped|TestLockout_ResetExpiredLockoutsClearsOnlyExpired' ./tests/integration/repository/` (constructor call sites changed).

**DB:** none
