# DAT-005: One-time rows (reset/magic links, recovery codes, device/CIBA approvals, consent challenges) are consumed with an unguarded read-then-write, so concurrent requests can spend them twice

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Data integrity |
| Severity | High |
| Confidence | Confirmed (traced in code; no isolation level is set anywhere, so PostgreSQL's READ COMMITTED applies) |
| Mode | Both |
| Component | `internal/authn/service_reset_password.go`, `service_magic_link.go`, `service_sms_login.go`; `internal/user/repository_user_token.go`, `service_account.go`; `internal/app/adapters_user.go`; `internal/oauth/repository_device_code.go`, `repository_ciba_request.go`, `repository_consent_challenge.go`, `service_authorize.go`; `internal/mfa/service_webauthn.go`, `repository_mfa_webauthn_credential.go` |

## Summary
The codebase has a good single-use pattern: `UPDATE … WHERE id = ? AND used = false`, then treat `RowsAffected == 0` as a conflict (auth codes, PAR, DPoP nonces, TOTP step, WebAuthn challenges, broker sessions, authorize requests). Lockouts and invites use `SELECT … FOR UPDATE`. Several other one-time rows skip both. They read the row (often in a transaction, but without a lock), then update it with `WHERE id = ?` only. Under READ COMMITTED the losing request waits for the winner's row lock, updates zero-or-one rows without error, and both requests commit.

## Evidence
Password reset — read `authn/service_reset_password.go:107`, consume `:222` → `user/repository_user_token.go:80-84`:
```go
return r.DB().Model(&UserToken{}).
    Where("user_token_uuid = ?", tokenUUID).
    Update("is_revoked", true).Error
```
Magic link — read `authn/service_magic_link.go:217-220`, revoke loop `:253-261` (same `RevokeByUUID`).
Recovery login with a backup code — read `user/service_account.go:921`, consume `:940` → `app/adapters_user.go:208-210`:
```go
return r.DB().Model(&user.UserMFABackupCode{}).Where("backup_code_id = ?", id).Updates(map[string]any{"used": true}).Error
```
(The MFA package's own repository is guarded: `mfa/repository_mfa_backup_code.go:54-69`.)
Device approval — the pending check is in Go (`oauth/service_device.go:183`), then `repository_device_code.go:105-114` updates `WHERE oauth_device_code_id = ?` only. CIBA is identical (`repository_ciba_request.go:99-113`).
Consent challenge — read `oauth/service_authorize.go:641`, a code is created at `:729`, delete at `:737` → `repository_consent_challenge.go:58-62` (delete result ignored).
WebAuthn sign count — compared in Go (`mfa/service_webauthn.go:346-347`), written unconditionally (`repository_mfa_webauthn_credential.go:62-69`).
SMS login attempt counter — `authn/service_sms_login.go:243-246` increments `failed_attempts` inside the transaction, then returns an error, which rolls the increment back on every wrong guess.

## Impact / failure scenario
- Two parallel submissions of one reset link both change the password, and one magic link yields two sessions.
- One recovery code gives two sessions.
- A late device or CIBA approval can flip a consumed or denied request back to `approved` with a different `user_id`, so the next poll mints a second token for another user. (Device tokens are unreachable today because of DAT-002 item 1; fixing that makes this race reachable.)
- One consent challenge yields two authorization codes when an existing grant's scopes are expanded.
- Concurrent WebAuthn assertions can move the counter backwards, defeating clone detection.
- SMS-login code guessing is limited only by expiry and the per-IP limit.

## Recommended fix
Apply the existing pattern everywhere: a state predicate in the `WHERE`, and `RowsAffected == 1` required, inside the same transaction as the side effect:
- `RevokeByUUID` → `WHERE user_token_uuid = ? AND is_revoked = false`.
- Backup-code adapter → `AND used = false`.
- Device/CIBA approve/deny → `AND status = 'pending' AND expires_at > now()`.
- Consent → `DELETE … RETURNING` or a conditional delete checked before the code is issued.
- Sign count → `UPDATE … SET sign_count = ? WHERE credential_id = ? AND sign_count < ?`.
Move `RecordFailure` for SMS login outside the rolled-back transaction, or commit it before returning the error. Add a lint or code-review rule: any `Update`/`Delete` on a one-time table must check `RowsAffected`.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | `user_tokens` password reset — `service_reset_password.go:222` / `repository_user_token.go:80` | ⬜ Todo |
| 2 | `user_tokens` magic link — `service_magic_link.go:253-261` | ⬜ Todo |
| 3 | `user_mfa_backup_codes` recovery login — `app/adapters_user.go:208` | ⬜ Todo |
| 4 | `oauth_device_codes` approve/deny — `repository_device_code.go:95-115` | ⬜ Todo |
| 5 | `oauth_ciba_requests` approve/deny — `repository_ciba_request.go:66-70, 99-113` | ⬜ Todo |
| 6 | `oauth_consent_challenges` consume — `repository_consent_challenge.go:58-62` | ⬜ Todo |
| 7 | `user_mfa_webauthn_credentials.sign_count` — `repository_mfa_webauthn_credential.go:62` | ⬜ Todo |
| 8 | `user_otps.failed_attempts` rolled back in SMS login — `service_sms_login.go:243` | ⬜ Todo |
| 9 | `account_link_requests` confirm — `repository_account_link_request.go:67-71` (unconditional `MarkConfirmed`) | ⬜ Todo |
| 10 | `user_otps` `MarkUsed` double spend — tracked in AUN-010 | ⬜ Todo |
| 11 | `oauth_refresh_tokens` rotation ignores `RowsAffected` (`service_token.go:470-474`, `repository_refresh_token.go:75-83`) — tracked in OAU-016 | ⬜ Todo |
| 12 | `webhook_delivery_history` retry claim — tracked in PLT-015 | ⬜ Todo |
| 13 | Guarded already: auth codes, PAR, DPoP nonce, TOTP step, WebAuthn challenge, broker session, authorize request, invite, lockout, outbox claim, MFA backup code | ✅ Done |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | N goroutines redeem one reset link / magic link / recovery code → exactly one success | integration | ⬜ Todo |
| 2 | Approve then consume a device code, then a late approve → no second token | integration | ⬜ Todo |
| 3 | Two parallel consent approvals → one code | integration | ⬜ Todo |
| 4 | Wrong SMS-login code persists `failed_attempts + 1` | integration | ⬜ Todo |

## Related
AUN-010, OAU-016, PLT-015, IDP-027 (SAML single-use guards not atomic), TST-012 (single-use concurrency on a real DB), DAT-002.

## Fix 2026-11-28
Done: item 3. The recovery-login backup-code adapter (`app/adapters_user.go` `MarkUsed`) now uses `WHERE backup_code_id = ? AND used = false`, sets `used_at`, and returns Conflict when no row matched, like mfa's own repository. Test `TestUserBackupCodeRepo_MarkUsed_SingleUse` failed before.

Left open (files owned by other fixers):
- Items 1-2: `RevokeByUUID` is also used by the "revoke all others" loops over tokens that may already be revoked, so it cannot fail on 0 rows. Add a guarded consume (`UPDATE user_tokens SET is_revoked = true WHERE user_token_uuid = ? AND is_revoked = false`, require 1 row) and call it at the consume points `authn/service_reset_password.go:259` and the magic-link consume in `authn/service_magic_link.go`.
- Items 4-6 (`internal/oauth` repositories), 7 (`internal/mfa`), 8-9 (`internal/authn`).

## Fix 2026-11-28 (second pass)
Item 7 done (commit `bf1a07cb`): `UpdateSignCount` (`internal/mfa/repository_mfa_webauthn_credential.go`) updates only `WHERE credential_id = ? AND (sign_count < new OR (sign_count = 0 AND new = 0))`. When no row matched it returns Unauthorized ("sign count regression"), so of two concurrent assertions replaying one counter only one passes. Authenticators that always report 0 still work. Test `TestUserMFAWebAuthnCredentialRepository_UpdateSignCount_Guarded` failed on the old code.
Left (authn and oauth, other fixers): items 1-2, 4-6, 8-9.

## Fix 2026-11-28 (sweep)
Re-verified on HEAD: items 1-2 were already fixed by AUN-010 (`ConsumeByUUID` compare-and-set at the reset and magic-link consume points; the "revoke the others" loops keep the plain `RevokeByUUID`), item 6 by OAU-035 (`DeleteChallengeByUUID` returns `ErrAlreadyConsumed` on 0 rows), item 9 by `MarkConfirmed`/`MarkUsed` guarding on status.
Commit `86aca72d` fixes items 4-5:
- `oauthDeviceCodeRepository.UpdateApproval` and `oauthCIBARequestRepository.UpdateApprovalContext` update only `WHERE status = 'pending' AND expires_at > now`; `UpdateStatus` (deny, expire) only `WHERE status = 'pending'`. Zero rows returns `apperror.Conflict`. Before, approving a device code or CIBA request that had already been redeemed (`consumed` / `expired`) set it back to `approved`, and the client could poll a second token set.
- `VerifyUserCode`, `DenyUserCode`, `ApproveRequest`, `DenyRequest` map that Conflict to `invalid_grant` ("no longer pending") instead of a 500. The housekeeping expire calls already ignore the error.
- Test: `TestDeviceAndCIBATransitions_RequirePending` (4 cases: the UPDATE must carry the status predicate and 0 rows must be a Conflict). Fails on the old code (no predicate; 0 rows returned nil). oauth package passes.
- Left: item 8 (`service_sms_login.go`, SMS-login fixer), items 10-12 tracked in AUN-010/OAU-016/PLT-015.

## Fix 2026-11-28 (sweep 3)
Item 8 done (commit `86e23e08`). `smsLoginService.VerifyOTP` recorded the wrong-code attempt inside the verify transaction and then returned an error, which rolled the increment back, so the 3-attempt cap never fired. The OTP ID is now captured in the transaction and `RecordFailure` runs after it on the base repository (committed on its own); a failure to record is still a 500 ("failed to record OTP attempt"), as before.
- Test: `TestVerifyOTP_WrongCodeAttemptSurvivesRollback` (authn; the mock's `WithTx` returns a separate tx repo). Fails on HEAD via `-overlay` ("must not be written inside the rolled-back transaction").
- Items 10-12 remain tracked in AUN-010 / OAU-016 / PLT-015 as before.
