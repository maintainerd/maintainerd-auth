# TST-002: Token-endpoint replay defenses are not asserted (refresh family revocation, code-replay revocation, PKCE downgrade, concurrent redemption)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap · Test quality |
| Severity | Critical |
| Tier | Unit |
| Component | `internal/oauth/service_token.go` (`exchangeAuthorizationCode`, `exchangeRefreshToken`) |

## Summary
The token endpoint has the right defenses: RFC 6749 §4.1.2 code-replay revocation, RFC 9700 refresh reuse detection with family revocation, PKCE downgrade rejection, and an atomic `MarkUsed`.

The tests, however, assert only the **error string returned to the attacker**, not the **defensive side effect**. If someone deleted the `RevokeByFamily` call, the `revokeTokensIssuedFromCode` call, or the PKCE-downgrade branch, every test would still pass. A stolen refresh token or intercepted code would then stay usable after detection.

## Current state
- Refresh reuse: `service_token_test.go:860-886` asserts only `oerr.Description` contains "revoked". The mock records `revokedFamilies` (`mock_repos_test.go:307-309`), but only `service_token_dpop_binding_test.go:69` reads it.
- Reuse grace window (`service_token.go:391-395`, `RefreshTokenReuseIntervalSeconds`) has no test: inside the window must not revoke, outside must.
- Code replay: `service_token_test.go:330-357` asserts only "already been used". `revokeTokensIssuedFromCode` is tested in isolation (`service_token_code_index_test.go:89`) but nobody asserts `Exchange` calls it. `RevokeByUserAndClient` (`service_token.go:190`) is a mock that returns `0, nil` and is never asserted (`mock_repos_test.go:311`).
- PKCE downgrade (`service_token.go:261-264`): no sub-test sends a `code_verifier` for a challenge-less code.
- `service_token_test.go:212-242` ("confidential client's code WITHOUT a challenge…") asserts **conditionally**: `if oerr != nil { assert.NotContains… }`. It passes even if the flow never succeeds.
- Concurrent redemption: the `ConflictError` branch of `MarkUsed` (`service_token.go:269-274`) has no test. The only `markUsedFn` returns a generic error (`service_token_test.go:490-526`, which expects `server_error`).
- `plain` method: `crypto.ValidatePKCEChallenge` rejects it (`tests/integration/oauth_pkce_test.go:47`), but there is no service-level test that `/authorize` refuses `code_challenge_method=plain`.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Given a revoked refresh token (outside the grace window), when it is presented | `invalid_grant`; `RevokeByFamily(familyID)` called **once with the stored family**; a critical `TokenReuse` auth event is logged with the tenant and user; no new refresh row is created | ⬜ Todo |
| 2 | Given a revoked refresh token inside `RefreshTokenReuseIntervalSeconds` | `invalid_grant`; **no** family revocation; no event (fake clock at the boundary −1 s / +1 s) | ⬜ Todo |
| 3 | Given rotation on and a valid refresh | old row `RevokeByID` called; new row in the **same family**; new hash ≠ old hash; response `refresh_token` ≠ request | 🟨 Partial (`:982` checks success only) |
| 4 | Given rotation off | no new refresh token is issued; the old one stays valid; the access token is re-minted | ⬜ Todo |
| 5 | Given a used auth code, when it is replayed | `invalid_grant`; `revokeTokensIssuedFromCode(codeHash, code)` and `RevokeByUserAndClient(user, client)` both called; critical event logged; **nothing minted** | ⬜ Todo |
| 6 | Given a code issued without a challenge, when `code_verifier` is sent | `invalid_grant` "code_verifier provided but … no code_challenge"; `MarkUsed` **not** called | ⬜ Todo |
| 7 | Given a confidential client and a challenge-less code without a verifier | **unconditional** success: 200 and all three artefacts returned (replaces the conditional test at `:212`) | ⬜ Todo |
| 8 | Given `MarkUsed` returns `*apperror.ConflictError` (lost race) | `invalid_grant` "already been used", not `server_error`; nothing minted | ⬜ Todo |
| 9 | Given a code issued to client A, when client B (same tenant) redeems it with A's redirect_uri | `invalid_grant`; `MarkUsed` not called (the code stays usable by A, per RFC) | 🟨 Partial (`:386` checks the error only) |
| 10 | Given an expired code (fake clock at `ExpiresAt` ± 1 s) | rejected at and after expiry; accepted 1 s before | 🟨 Partial |
| 11 | Given a refresh credential whose client is now disabled, or whose user is now inactive | `invalid_grant`; nothing minted | ⬜ Todo |
| 12 | Given a refresh request that widens scope beyond the stored scope | `invalid_scope` (exists, `:1229`); also asserts the stored row is **not** revoked by the failed attempt | 🟨 Partial |
| 13 | Given `code_challenge_method=plain` at `/authorize` | rejected `invalid_request` (only S256 is supported) | ⬜ Todo |
| 14 | Given a PKCE verifier at the length boundaries 42/43/128/129 and with illegal chars | 42 and 129 rejected, 43 and 128 accepted (RFC 7636 §4.1) | ⬜ Todo |

## Harness / tooling needed
- Make `mockOAuthRefreshTokenRepo.RevokeByUserAndClient` and `RevokeByID` record calls (like `RevokeByFamily` already does).
- Fake clock (TST-027) for the grace-window and expiry boundaries.
- Real-DB concurrency versions of cases 5 and 8 live in TST-012.

## Done when
- [ ] Deleting any of `service_token.go:189`, `:190`, `:261-264` or `:407` fails a test
- [ ] No conditional assertions remain in `service_token_test.go`
- [ ] Mutation run (TST-020) on `exchangeAuthorizationCode` and `exchangeRefreshToken` shows no surviving guard mutants

## Related
SECURITY-TEST-MATRIX rows 8–10; guard-mutation rows 2–4; TST-012, TST-020.

## Re-audit 2026-11-28
Measured with guard deletion (`go test -overlay`, whole `./internal/oauth/` suite):
- Survive (no test fails): PKCE downgrade `service_token.go:261`; refresh-reuse `RevokeByFamily` call `:407`.
- Killed (tests catch them): code reuse branch `:167`, code expiry `:196`, code client `:202`, code tenant `:206`, redirect_uri `:217`, PKCE public-client required `:243`, PKCE verify `:252`, refresh reuse branch `:390`, refresh client `:419`, refresh tenant `:423`, refresh DPoP required `:434`, refresh DPoP key `:440`, refresh scope subset `:492`, revoke ownership `:740`.
Two further code-path guards also survive and are filed in TST-028 because their root cause is unasserted minted claims: the audience-swap refusal `:316` and carrying the code's audience into the credential `:320`.

## Fix 2026-11-28
Tests only. Added in `internal/oauth/service_token_minted_claims_test.go`:
- `TestExchangeRefreshToken_ReuseRevokesFamily` (case 1): a revoked refresh token presented outside the grace window gives `invalid_grant`, `RevokeByFamily` is called with exactly the stored family, and no new refresh row is created. Kills M12.
- `TestExchangeAuthorizationCode_ReplayRevokesIssuedTokens` (case 5): replaying a used code revokes the user's refresh tokens for that client (`RevokeByUserAndClient(1, 10)`). Kills the replay-revocation deletion (old guard row 3).
- `TestExchangeAuthorizationCode_PKCEDowngradeRefused` (case 6): a `code_verifier` for a challenge-less code gets `invalid_grant` "…no code_challenge", and `MarkUsed` is not called. Kills M08.
- `TestExchangeAuthorizationCode_ConcurrentRedemptionIsInvalidGrant` (case 8): a `*apperror.ConflictError` from `MarkUsed` gives `invalid_grant` "already been used", not `server_error`, and nothing is minted.
- Case 7: the conditional test in `service_token_test.go` ("a confidential client's code WITHOUT a challenge…") is now unconditional. It asserts success and all three artefacts. It could never pass before because `mockConfidentialClientRows` put the secret hash in a `secret` column that maps to no field (`Client.SecretHash` is `secret_hash`), so the client always failed authentication. That was a fixture bug, not a product bug; the column is renamed.

Left open (Partial): case 2 (grace window without revocation, needs a fake clock or security-setting fixture), 4 (rotation off), 9–14.

## Fix 2026-11-28
No new unit cases this pass. At the integration tier, `TestExternalClientRoundTrip` asserts on real Postgres and Redis that:
- a replayed code is `invalid_grant`, and the access token first issued from it is then refused at `/oauth/userinfo` (401) (the effect of case 5);
- refresh rotates (case 3: the new refresh token differs and its access token is accepted).

Left open: cases 2, 4, 9–14.

## Fix 2026-11-28 (sweep 3)
Tests only. `tests/e2e/rp_oidc_test.go` `TestRP_RefreshRotationAndRevocation` on the real token endpoint:
- Case 2: replaying an old refresh credential INSIDE the reuse grace window is `invalid_grant` "already been used" and does not revoke the family.
- Case 1 at e2e: after the window (the revocation is aged in the DB instead of sleeping), the replay revokes the family and the newest credential stops working.
- Case 3: three rotations, each new; RFC 7009 revocation ends a refresh credential.
- `TestRP_GoOIDC_AuthorizationCodePKCE`: the code is single use and bound to its verifier (wrong verifier → `invalid_grant`).
- Guard mutants M08 (PKCE downgrade) and M12 (family revocation) are in the nightly curated mutation run (`scripts/mutation_guards.py`).

Left open: case 4 (rotation turned off by policy), 9–14.

## Fix 2026-12-03
Tests only, on the real token endpoint (`tests/e2e/code_refresh_guards_test.go`):
- `TestAuthorizationCode_Guards`: case 9 (another client of the same tenant redeeming A's code with A's redirect URI and the right verifier is `invalid_grant`; the code is not burnt and A then redeems it), case 10 (`expires_at` one second in the past → `invalid_grant`; two seconds in the future → 200), case 13 (`code_challenge_method=plain` → `invalid_request`, no code), case 14 (verifier of 42 and 129 characters, and 43 characters with a reserved `!`, are refused with no token; 43 and 128 accepted).
- `TestRefreshToken_Guards`: case 12 (a widened scope is `invalid_scope` and the same credential then refreshes, so the failure did not revoke it), case 11 (client set inactive → refused with no token; user suspended → `invalid_grant`), case 4 (with `rotate_refresh_tokens: false` in the tenant session policy, two refreshes with the same credential both succeed, each mints a new access token, no different refresh credential is returned, and the stored row is not revoked).
Cases 1–3 and 5–8 were closed in earlier sweeps.
