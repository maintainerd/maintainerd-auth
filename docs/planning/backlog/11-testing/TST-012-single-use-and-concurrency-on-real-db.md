# TST-012: Single-use and concurrency guarantees have never run against Postgres (codes, refresh rotation, device/CIBA, DPoP nonce, TOTP step, recovery links, setup lock)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | High |
| Tier | Integration |
| Component | `internal/oauth/repository_*` (`auth_code`, `refresh_token`, `oauth_authorize_request`, `device_code`, `ciba_request`, `oauth_dpop_nonce`, `token_revocation`), `internal/mfa/repository_mfa_totp_secret.go`, `internal/mfa/repository_webauthn_challenge.go`, `internal/authn/repository_*`, `internal/setup` |

## Summary
Single-use is enforced by conditional UPDATEs, for example `MarkUsed`: `UPDATE … SET used=true WHERE id=? AND used=false`, then `RowsAffected==0 ⇒ Conflict` (`repository_auth_code.go:60-74`). Lockout and setup rely on `SELECT … FOR UPDATE` and unique constraints.

These semantics only exist in a real database. With sqlmock the test merely asserts that the SQL text was emitted. Many of the consume methods are not even exercised that way (0 %). A race in any of them means a replayable credential: two concurrent redemptions of one auth code, device code or reset link would both succeed.

## Current state
- 0 % (from `go tool cover -func`): `oauth_authorize_request.Consume`, `device_code.ConsumeApproved`, `ciba_request.ConsumeApproved`, `oauth_dpop_nonce.SaveNonce`/`ConsumeNonce`, `oauth_token_revocation.Revoke`/`IsRevoked`, `refresh_token.RevokeBySession`, `token_revocation_jti.IsRevokedByJTI`, `webauthn_challenge.Store`/`Consume`, `authn/repository_account_link_request.MarkUsed`, `authn/repository_user_session.*`, `authn/repository_user_lockout.*`.
- sqlmock-only: `auth_code.MarkUsed`, `refresh_token.RevokeByFamily` (`repository_oauth_test.go:433`), `mfa_totp_secret.MarkStepUsed` (`repository_mfa_totp_secret_test.go:75-88`).
- Service-level conflict handling for `MarkUsed` is also untested (TST-002 case 8).
- `invite/service_invite_test.go` has a revoke-vs-accept race test with fakes (`TestInviteService_RevokeInvite_LosesRaceToAcceptance`). It is a good model, but it does not use the DB.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | 20 goroutines redeem the same auth code at `/oauth/token` (real router, real DB) | exactly 1 × 200; 19 × `invalid_grant`; after the race, the winner's access JTI is denylisted and refresh revoked (RFC 6749 §4.1.2 replay rule) | ⬜ Todo |
| 2 | 20 goroutines refresh with the same refresh credential (rotation on) | exactly 1 success; the others → `invalid_grant`; **the family is revoked** (reuse detected); a subsequent refresh with the winner's new credential fails | ⬜ Todo |
| 3 | Same as 2 within the reuse grace interval | 1 success; others rejected without revoking the family | ⬜ Todo |
| 4 | Device code: 10 concurrent polls after approval | exactly one issuance (`ConsumeApproved`) | ⬜ Todo |
| 5 | CIBA: 10 concurrent polls after approval | exactly one issuance | ⬜ Todo |
| 6 | PAR `request_uri`: used twice, and used after expiry | second → error; expired → error (`Consume`) | ⬜ Todo |
| 7 | DPoP nonce: the same nonce consumed by two requests | one accepted, one `use_dpop_nonce` | ⬜ Todo |
| 8 | TOTP: the same code (same step) verified concurrently by 10 requests | exactly 1 accepted (`MarkStepUsed` `WHERE last_used_step < ?`) | ⬜ Todo |
| 9 | WebAuthn challenge consumed concurrently | exactly 1 | ⬜ Todo |
| 10 | Reset link / magic link / email-verify / invite / account-link: 10 concurrent redemptions | exactly 1 success each | ⬜ Todo |
| 11 | Setup: two concurrent `CreateTenant` + `CreateAdmin` + `CompleteSetup` before the lock | exactly one system tenant and one bootstrap admin; the lock is set once | ⬜ Todo |
| 12 | Lockout `RecordFailure` concurrency (shared with TST-001 case 8) | attempts == N; `JustLocked` once | ⬜ Todo |
| 13 | Expiry sweepers (`DeleteExpired`, `CleanupRunner`, `SweepExpiredBrokerSessions`) | delete only expired rows; never touch active ones; idempotent | ⬜ Todo |
| 14 | Refresh `RevokeBySession` / `RevokeByUserAndClient` / `RevokeByFamily` | affect only the intended rows; other users, clients and tenants untouched | ⬜ Todo |

## Harness / tooling needed
- TST-011 harness, plus `RaceN(n, fn)` with a `sync.WaitGroup` start barrier (H2).
- Run with `-race` and `-count=3` in CI to shake out non-determinism.

## Done when
- [ ] Every consume or mark-used repository method has a real-DB concurrency test with "exactly one winner"
- [ ] Every 0 % repository method listed above is covered by integration tests

## Related
SECURITY-TEST-MATRIX rows 7–10, 20, 22, 37; TST-002, TST-009, TST-010, TST-011.

## Fix 2026-11-28
On the TST-011 harness (real Postgres):
- Case 1 at repository level: `TestAuthCodeMarkUsed_ExactlyOneConcurrentWinner`. 20 concurrent `MarkUsed` on one code give exactly 1 success and 19 `ConflictError`. The `AND used = false` deletion mutant fails it. The router-level replay rule (a replayed code revokes the first access token) is asserted in `TestExternalClientRoundTrip`.
- Case 11 (one-shot part): `TestHarness_SetupBootstrapIsOneShot`.
- Case 12: `TestLockoutRecordFailure_ConcurrentAttemptsLockOnce`. 10 concurrent failures with threshold 5: `JustLocked` exactly once, `failed_count` = 10, no error or deadlock.
- RelayState single-use race found (see TST-003): not atomic.

Left open: cases 2–10, 13, 14 and the concurrent-setup half of 11. The harness and the `race(n, fn)` start-barrier helper in `tests/integration/repository` are in place for them.

## Fix 2026-11-28 (sweep 3)
Tests only, real stack:
- Refresh family revocation after the grace window and grace-window replay without revocation (`tests/e2e/rp_oidc_test.go`).
- Device code single issuance (`TestDeviceFlow_SingleIssuance`): approved once, redeemed once; the poll interval is aged in the DB instead of sleeping.
- private_key_jwt assertion single use (`TestTokenEndpoint_PrivateKeyJWT`: a replayed assertion is `invalid_client`).
These are sequential replays, not concurrent races.

Left open: concurrent races for refresh rotation, consent, PAR, device approval, CIBA (cases 2–10, 13, 14) with the `race(n, fn)` helper in `tests/integration/repository`, and the concurrent-setup half of 11.

## Fix 2026-12-03
Tests only, concurrent this time:
- `tests/e2e/concurrency_test.go` `TestConcurrency_SingleUseUnderRace` (real routers, barrier-released goroutines): case 1 (12 redemptions of one code → exactly one 200, the rest `invalid_grant`), cases 2–3 (12 refreshes of one credential → one 200; inside the grace window the winner's new credential still works, so the losers revoked nothing), case 4 (12 polls of one approved device code → one issuance), case 8 (6 MFA verifications of one TOTP step → one session), case 10 (12 redemptions of one magic link and of one reset link → one each; a raced email-verification code ends spent).
- `tests/integration/repository/revocation_scope_test.go`: case 9 (`TestWebAuthnChallenge_ConcurrentConsume`, 20 consumes → one), case 13 (`TestSweepers_DeleteOnlyExpired`: refresh and OTP sweepers delete only expired rows, a second pass changes nothing), case 14 (`TestRefreshRevocation_ScopesToItsRows`: `RevokeBySession`, `RevokeByFamily`, `RevokeByUserAndClient`, `RevokeByUserID` touch only their rows).

Left, with the plan:
- Case 5 (CIBA concurrent polls): blocked by the CIBA bug under TST-014 (no client can use CIBA). Once fixed, add a `raceN` poll to `TestCIBA_SingleIssuance`.
- Case 6: PAR `request_uri` used twice and after expiry (`POST /oauth/par`, then two `/authorize?request_uri=` calls; age `expires_at` in the DB).
- Case 7: DPoP nonce consumed twice (a `dpop_required` client; two token requests with the same `DPoP-Nonce`).
- Case 11: two concurrent setup runs on an empty database (needs a second harness DB, the shared one is already bootstrapped).
- Case 10 rest: invite accept and account-link confirm raced; case 13 rest: `CleanupRunner` and the broker-session sweeper.

## Fix 2026-12-04
Cases added (real Postgres):
- Case 5: `tests/integration/repository/single_use_wave2_test.go` `TestCIBA_ConsumeApprovedOnce`: 10 concurrent `ConsumeApproved` on one approved request → 1 win, 9 `ConflictError`; a pending request is never redeemable.
- Case 6: `tests/integration/par_single_use_test.go` `TestPAR_RequestURIIsSingleUse` (real routers): used twice → second `invalid_request`; 10 concurrent uses → exactly one starts an authorization, the losers are client errors; expired (aged in the DB) → `invalid_request`.
- Case 7: `TestDPoPNonce_ConsumeOnce`: 20 concurrent `ConsumeNonce` → exactly one accepted; expired and unknown nonces never.
- Case 10 rest: `TestInvite_MarkAsUsedOnce` (10 acceptances → 1, rest `ErrInviteAlreadyUsed`, `used_at` set; a revoked invite cannot be accepted), `TestAccountLink_MarkUsedOnce` (10 → exactly one transition to used; a pending request is not usable).
- Case 11: `tests/integration/setup_race_test.go` `TestSetup_ConcurrentBootstrapHasOneWinner`: a fresh database in the harness container; 6 concurrent `CreateTenant` → 1 system tenant; 6 concurrent `CreateAdmin` → 1 super-admin and 1 owner (held by `uq_tenants_single_system` and `uq_tenant_members_one_owner`); concurrent `CompleteSetup` is idempotent; a later `CreateAdmin` is refused.
- Case 13 rest: `TestBrokerSession_ConsumeOnceAndSweep` (10 concurrent callbacks consume once; `DeleteExpired` removes only expired rows, idempotently), `TestCleanupRunner_PurgesOnlyExpired` (the real `StartCleanupRunner` on a 20 ms ticker removes expired PAR, DPoP-nonce, CIBA and broker rows and keeps the live ones).

**Bug found and fixed:** `internal/oauth/service_par.go:221` (`ConsumeRequestURI`): the loser of a concurrent `request_uri` race got `500 server_error` (its `MarkUsed` conflict was treated as a DB failure). Single use still held (exactly one winner), but a replay now answers `invalid_request` "request_uri not found or already used" like the sequential case. `TestPAR_RequestURIIsSingleUse/raced` failed before the fix (500 server_error); unit `TestOAuthPARService_ConsumeRequestURI_MarkUsedError/markUsed_conflict_is_a_replay`.

Left: HTTP-level CIBA poll race (TST-014 CIBA bug) and HTTP-level DPoP-nonce replay.

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run 'TestCIBA_ConsumeApprovedOnce|TestDPoPNonce_ConsumeOnce|TestInvite_MarkAsUsedOnce|TestAccountLink_MarkUsedOnce|TestBrokerSession_ConsumeOnceAndSweep|TestCleanupRunner_PurgesOnlyExpired' ./tests/integration/repository/`; `-run 'TestPAR_RequestURIIsSingleUse|TestSetup_ConcurrentBootstrapHasOneWinner' ./tests/integration/`; unit `./internal/oauth`.

**DB:** none

## Fix 2026-12-05
Case 5 at HTTP level: `tests/e2e/ciba_test.go` `TestCIBA_SingleIssuance/approved:_concurrent_polls_are_redeemed_once`: one approved `auth_req_id`, ten token-endpoint polls released by the `raceN` barrier (the e2e package's own helper in `concurrency_test.go`) through the real router and database: exactly one 200, exactly one response carries tokens, every loser is a 4xx. Left: case 7 HTTP replay of one DPoP nonce (repository level is covered by `TestDPoPNonce_ConsumeOnce`).

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags e2e -run 'TestCIBA_SingleIssuance' ./tests/e2e/`

**DB:** none

## Fix 2026-12-05
Case 7 at HTTP level: `tests/integration/dpop_nonce_replay_test.go` `TestDPoPNonce_ReplayAtTheTokenEndpoint`. The test creates its own `dpop_required` m2m client through `POST /clients`, signs ES256 proofs (fresh `jti` each, so the proof-jti guard is not what refuses a replay) and drives `POST /oauth/token` on the real public router: a proof without a nonce → 400 `use_dpop_nonce` + `DPoP-Nonce`; that nonce → 200 with `token_type` DPoP; the same nonce again → re-challenged with a different nonce, which then works once; an unknown nonce → challenged; ten concurrent requests on one nonce (barrier-released) → exactly one 200, nine `use_dpop_nonce` with new nonces.

**Bugs found and fixed** (commit `fix(dpop): enforce the server nonce for dpop_required clients and bind client_credentials tokens`):
- `internal/app/adapters_oauth_dpop.go:28`: the requirement resolver scanned `dpop_required` into an untagged `DPoPRequired` field, which GORM names `d_po_p_required`, so every client resolved as not required and the RFC 9449 §8 nonce gate never fired for anyone. Tagged `gorm:"column:dpop_required"`. Regression `internal/app` `TestOAuthDPoPRequirementResolver_ReadsDPoPRequired` (fails before); the integration test got 200 for a nonce-less proof before.
- `internal/oauth/service_token.go` `exchangeClientCredentials`: a validated DPoP proof was ignored and the token was a plain Bearer with no `cnf.jkt`, so a `dpop_required` machine client held an unbound credential. Now bound like every other grant (`token_type` DPoP, `cnf.jkt`). Regression `TestClientCredentials_DPoPProofBindsTheToken` (fails before).

Finding (not fixed): `ConsumeNonce` looks a nonce up by value only, so a nonce issued to client A can satisfy client B's challenge. Single use still holds; binding nonces to the client would need the store interface to take the client id.

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run 'TestDPoPNonce_ReplayAtTheTokenEndpoint' ./tests/integration/`; unit `./internal/oauth ./internal/app`.

**DB:** none
