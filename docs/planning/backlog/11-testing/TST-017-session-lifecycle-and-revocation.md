# TST-017: Session lifecycle is not proven: fixation, revocation propagation, logout, and back-channel delivery

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | High |
| Tier | Integration · E2E |
| Component | `internal/authn/service_session.go`, `repository_user_session.go`, `internal/platform/middleware/session_middleware.go`, `internal/oauth/service_session.go` (end_session), `service_backchannel_logout.go`, `internal/platform/cache` (JTI denylist), `internal/user` (sessions, change password) |

## Summary
"Log out everywhere", "revoke this device", "change password ends other sessions" and "admin disables a user" each have to propagate to three places:
- the session store;
- the refresh credentials;
- the JTI denylist for live access JWTs.

They also have to reach downstream RPs, through back-channel logout. Today each piece is unit-tested against mocks. The real session repository is 0 %, the denylist is tested only via miniredis (and that package does not compile), and nobody checks that a revoked session actually stops a live JWT at a protected route. Session fixation (reusing a pre-login identifier after authentication) has no test at all.

## Current state
- `authn/repository_user_session.go`: `FindActiveByUUID`, `RevokeByUUID`, `RevokeAllByUserID`, `RevokeAllExceptUUID`, `DeleteExpired` are all 0 %.
- `session_middleware_test.go`: a JWT without `sid` is rejected for user subjects; `sid` is validated against the store (mock).
- `service_reset_password_test.go:559,598`: revocation goes through the canonical session store (mock).
- `user/service_account_change_password_test.go:62` stubs `RevokeAllExceptUUID`.
- `oauth/service_session_test.go:325-414`: post-logout redirect validation, good.
- `NewBackchannelLogoutNotifier` has no production caller; `Notify`, `deliver` and `isDeliverableLogoutURI` are 0 %.
- `grep -rni fixation internal --include='*_test.go'` returns nothing.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Fixation: a pre-login cookie or session identifier set by the attacker, then the victim logs in | the post-login session id is new; the pre-login id is not authenticated | ⬜ Todo |
| 2 | Step-up re-auth rotates or upgrades the session without reusing an attacker-known identifier | — | ⬜ Todo |
| 3 | Revoke one session (`/account/sessions/{id}` DELETE) | that session's access JWT → 401 on the next request (JTI denylisted or `sid` invalid); its refresh credential → `invalid_grant`; other sessions unaffected | ⬜ Todo |
| 4 | "Log out all other sessions" | all except the current one stop working | ⬜ Todo |
| 5 | Password change and password reset | other sessions and refresh credentials revoked per the tenant policy (`ShouldRevokeSessionsOnPasswordChange`) | 🟨 Partial (mocked) |
| 6 | Admin disables the user / removes their role | the next request → 401/403 within the cache TTL; the user-context cache is invalidated (real Redis) | ⬜ Todo |
| 7 | Logout via `end_session` | the hosted-login session cookie is cleared (`Max-Age=0`, same Domain/Path), the server session is revoked, and refresh credentials for that `sid` are revoked (`RevokeBySession`, 0 %) | ⬜ Todo |
| 8 | Session idle and absolute timeouts per tenant policy (fake clock or short config) | expired → 401; activity extends idle but not absolute | ⬜ Todo |
| 9 | Concurrent-session limit (if `CountActive` enforces one) | the N+1th login evicts or refuses per policy | ⬜ Todo |
| 10 | Back-channel logout (once wired): an RP with a `backchannel_logout_uri` receives a logout JWT with `events`, `sid`, `sub`; `aud` = client; it is **not** an id_token (no `nonce`) | the receiving RP stub validates it; delivery goes through a pinned SSRF-safe dialer (TST-006) | ⬜ Todo |
| 11 | Inbound `/oauth/logout/backchannel` replay protection (`logout_replay_test.go` exists, unit) at integration level with real Redis | the same `jti` twice → second rejected | 🟨 Partial |
| 12 | JTI denylist TTL never outlives the JWT and never undercuts it (real Redis; `service_token_code_index_test.go:110` covers the unit computation) | — | 🟨 Partial |

## Harness / tooling needed
- TST-011 (integration) for cases 3–9, 11–12. TST-014 (e2e) for cases 1, 2, 7 and 10 in a browser. An RP stub container for case 10.

## Done when
- [ ] Every revocation entry point has an integration test proving a live access JWT stops working
- [ ] A fixation test exists for the hosted login
- [ ] Back-channel logout is either wired and tested, or removed

## Related
SECURITY-TEST-MATRIX row 17; TST-006, TST-011, TST-014, TST-016.

## Fix 2026-11-28 (sweep 3)
Tests only, real stack:
- Case 3: `TestAccountSessions_RevocationStopsLiveTokens/revoke_one_session` (e2e). Revoking the phone's session makes its live cookie token 401 on the next request; the laptop is untouched.
- Case 4: `.../sign_out_other_devices`: two other sessions die, the caller's survives.
- Case 6: `TestSessionRevocation_AdminSuspendsUser` (integration). After the user-context cache is warmed, suspending the user makes the live token fail on the next request, and sign-in is refused.
- Case 7: logout (`TestHostedLogin_CookiesCSRFAndLogout`) and RP-initiated logout (`TestCrossSiteSPA_RPInitiatedLogout`) clear the cookies (same Path), revoke the server session (a copied cookie stops working) and the session's refresh credential.
- Case 12: `TestJTIDenylist_TTLMatchesTokenLifetime`: the real Redis key `jti:deny:<jti>` has a TTL ≥ the token's remaining life − 5 s and ≤ remaining + 2 min; the token is 401 meanwhile.

Left open: cases 1–2 (session fixation in a browser), 5 at integration level, 8 (idle/absolute timeouts), 9, 10 (back-channel logout is still unwired), 11 at integration level.

## Fix 2026-12-03
Tests only, real stack (`tests/e2e/session_lifecycle_test.go`, `tests/e2e/mfa_test.go`):
- Case 1: `TestSession_FixationAndConcurrentLimit` — an attacker's valid session cookie planted in the victim's browser is replaced at the victim's login (new credential, new `sid`); the planted one still belongs to the attacker and never sees the victim's account.
- Case 2: `TestMFA_TOTPLoginAndStepUp` — step-up mints a NEW acr=2 token with a fresh `auth_time`; the presented acr=1 token is never elevated, and the step-up challenge is single use.
- Case 5: `TestSession_PasswordChangeAndTimeouts` — `PUT /account/password` ends the other session (401 on its next request) and keeps the caller's; the old password is dead. An admin password reset (`PUT /users/{uuid}/password`) ends every session.
- Case 8: idle past `idle_timeout_seconds` → 401; past `expires_at` → 401 however active; a request moves `last_active_at` forward and never `expires_at`.
- Case 9: the sixth sign-in evicts the oldest of five sessions (`max_concurrent_sessions` default 5); five stay active.
- Case 10: `TestBackchannelLogout_DeliveryAndInboundReplay` — after the user signs in to an RP with a `backchannel_logout_uri` (an httptest RP), logout delivers a `logout+jwt` that verifies under the published key, with `iss`, the session's `sid`, `sub`, `aud` = the client, the back-channel `events` member and no `nonce`; it is not accepted as an access token.
- Case 11: an inbound `POST /oauth/logout/backchannel` logout token is accepted once and its replay is 400 (real Redis).
Cases 3, 4, 6, 7 and 12 were closed in sweep 3.
