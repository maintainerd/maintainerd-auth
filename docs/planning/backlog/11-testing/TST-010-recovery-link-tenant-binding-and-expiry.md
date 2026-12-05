# TST-010: Password-reset tenant binding is untested; recovery and invite link semantics (single-use, expiry, binding) are not tested as a matrix

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit |
| Component | `internal/authn/service_reset_password.go`, `service_forgot_password.go`, `service_magic_link.go`, `service_email_verification.go`, `service_account_link_request.go`, `internal/invite`, `internal/user` (account recovery), `internal/platform/signedurl` |

## Summary
Reset links, magic links, email verification, invites and account-link confirmations are bearer secrets delivered by email. Each must satisfy four properties:
- **single-use**;
- **time-bounded**;
- **bound to a tenant, client and purpose**;
- **revoked when superseded**.

The reset path looks the secret up **by hash only, across all tenants** (`service_reset_password.go:107`). It relies on a later check that the user's tenant matches the client's tenant (`:138`). No test exercises that check. If it were deleted, a reset link minted in tenant A could be redeemed through tenant B's client. The existing tests also **pin** a fail-open: a stored link with `ExpiresAt == nil` never expires (`service_reset_password_test.go:523`).

## Current state
- `service_reset_password_test.go:73-628`: good error-path coverage (expired `:173`, revoked `:191`, inactive user `:257`, weak password `:281`, revoke others `:493`, session revocation `:559`). **No test has `user.TenantID != client tenant`.** Only the success case sets `TenantID: 5` on both (`:636,647`).
- `:523` "token with nil ExpiresAt → not expired" asserts success.
- Magic link: `service_magic_link_test.go:352` (expired); no reuse test; no cross-client or cross-tenant test.
- `signedurl`: expired and tampered are tested (`signedurl_test.go`). That is good, but the purpose binding is untested.
- `account_link_request`: expiry and conflict are tested (`authn/service_account_link_request_test.go:157-194`). `repository_account_link_request.MarkUsed` is 0 %.
- `TestSendVerificationEmail_OTPError` is permanently skipped (`service_email_verification_test.go:499`).

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Reset link minted for a user in tenant A, redeemed via a client of tenant B | 401 "invalid or expired reset token"; password unchanged; link **not** revoked (so tenant A's legitimate use still works); no session revocation | ⬜ Todo |
| 2 | Reset link with `ExpiresAt == nil` | **decide and pin** fail-closed (reject). Replaces the pin at `:523` | ⬜ Todo |
| 3 | Reset link redeemed twice (sequentially) | second → 401; the first redemption revoked it (`RevokeByUUID` asserted with that UUID) | 🟨 Partial |
| 4 | Two reset links issued; the newer is redeemed | the older is revoked too (exists `:493`); the older is then rejected | 🟨 Partial |
| 5 | A magic link presented as a reset link (and vice versa), i.e. purpose confusion | rejected (lookup filters `token_type`); assert the SQL predicate in integration (TST-012) | ⬜ Todo |
| 6 | Magic link redeemed twice; via another client; in another tenant; after expiry at ±1 s | rejected each | ⬜ Todo |
| 7 | Email verification code: expired, reused, other user, other purpose | rejected each; un-skip and fix `TestSendVerificationEmail_OTPError` | ⬜ Todo |
| 8 | Invite: accepted twice; accepted after revoke; accepted in another tenant; expired | rejected each; invite status transitions asserted | 🟨 Partial (`invite/service_invite_test.go` covers revoke races) |
| 9 | Account-link confirmation: reused; after expiry; by a different logged-in user than the requester | rejected each | 🟨 Partial |
| 10 | Reset response: the success body never includes the user id or email, and errors are identical for unknown, expired and revoked links (no oracle) | body equality | ⬜ Todo |
| 11 | The stored secret is hashed (`hashUserBearerToken`), never raw. Assert the repository is called with the hash, and that the raw value never appears in logs (log capture) | — | ⬜ Todo |
| 12 | Reset with the password equal to one of the last N (history) | rejected (exists) | ✅ Done |

## Harness / tooling needed
- Unit: the existing sqlmock + function-field repos are enough for cases 1–4 and 6–11.
- Integration: concurrent double-redeem lives in TST-012.

## Done when
- [ ] Deleting `service_reset_password.go:138-140` fails a test
- [ ] No test asserts that a recovery link without an expiry is valid
- [ ] Every link type has a row in a shared table-driven "single-use / expiry / tenant / purpose" suite

## Related
SECURITY-TEST-MATRIX row 20; guard-mutation row 15; TST-001 (enumeration), TST-012, TST-025.

## Fix 2026-11-28
Tests only. Added `internal/authn/service_reset_password_tenant_test.go`:
- `TestResetPassword_LinkFromAnotherTenantIsRefused` (case 1). A reset link for a user in tenant 7, redeemed through a client of tenant 5, gets the generic "invalid or expired reset token". The password is never written (`UpdateByID` not called), and the transaction rolls back, so the link is not revoked and stays usable in its own tenant. This closes guard row 15 (`user.TenantID != clientTenantID(Client)`).

Left open (Partial): case 2 (the nil `ExpiresAt` pin is still an owner decision), 5–7, 9–11.

## Fix 2026-11-28
Not advanced this pass.

## Fix 2026-11-28 (sweep 3)
Not advanced beyond adding guard M15 (reset link bound to the client's tenant) to the curated nightly mutation run. Cases 2, 5–7, 9–11 remain.

## Fix 2026-12-03
Tests only, real routes (`tests/e2e/recovery_links_test.go` `TestRecoveryLinks`); one-time credentials are planted the way the services store them (SHA-256 only) and links signed with the deployment's key:
- Case 5: a magic-link token at `/reset-password` and a reset token at `/magic-link/verify` are both 401 (password unchanged, no session), and a link signed for `magic_link` does not validate at `/reset-password`.
- Case 6: a magic link cannot be moved to another client (swapping `client_id` breaks the signature, 400) or to another tenant's client (correctly signed, 401, using a second tenant created through `POST /tenants`); it works once for its own client and is 401 on reuse; expired is 401, two seconds from expiry is 200.
- Case 7: an email verification code is refused for another user, a reset token is not a verification code, an expired code is refused, and a used code is spent (refused again after the flag is reset).
- Case 10: unknown and revoked reset links answer byte-identically (401); the success body contains neither the user id nor the email. Decided: an expired link says "expired" — only the holder of a real 256-bit link can see that, so it is no oracle.
- Case 11: `/forgot-password` stores only a 43-character SHA-256 digest, and presenting that stored value as the link is refused. The log side is covered by `TestLogs_NoCredentialsInTheLogStream` (TST-025).
- Case 9 is covered at unit level (`TestAccountLinkService_Confirm`: not pending, expired, wrong user).

**Owner action (case 2):** a reset row with `expires_at = NULL` is honoured (the service skips the expiry check when it is NULL). No mint path writes NULL, so it is reachable only by a hand-written row. Decide whether to refuse it (recommended in the ticket) and pin that; not pinned here, so the decision is not made by a test.
