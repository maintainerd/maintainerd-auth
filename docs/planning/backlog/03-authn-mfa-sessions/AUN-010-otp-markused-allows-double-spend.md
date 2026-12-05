# AUN-010: One-time SMS/email codes can be spent twice — MarkUsed has no `used = false` guard

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Security |
| Severity | Medium |
| Confidence | Confirmed (re-audit 2026-11-28) — `MarkUsed` has no `used = false` predicate and no RowsAffected check, and `FindValid` takes no row lock, so under READ COMMITTED the second UPDATE waits and then succeeds; the race is a code fact. The concurrent integration test is still recommended as the regression test |
| Mode | Both |
| Component | `internal/notifier/repository_user_otp.go`, `internal/authn/service_sms_login.go`, `internal/mfa/service_mfa.go`, `internal/user/service_account.go` |
| Standard | OWASP ASVS v4 V2.8.1 / V2.8.4 (one-time codes must be single-use); NIST SP 800-63B §5.1.4.2 |

## Summary
`UserOTPRepository.MarkUsed` issues an unconditional `UPDATE ... SET used = true WHERE user_otp_id = ?` and ignores `RowsAffected`. Two requests that read the same valid OTP row concurrently both pass the hash comparison and both "consume" it, so one code can mint two sessions. The sibling one-time credential in the same codebase — backup codes — gets this right, which is the clearest evidence of the omission.

## Evidence

No guard, no row-count check — `internal/notifier/repository_user_otp.go:79`
```go
func (r *userOTPRepository) MarkUsed(id int64) error {
	return r.DB().Model(&UserOTP{}).
		Where("user_otp_id = ?", id).
		Update("used", true).Error
}
```

The backup-code repository does it correctly — `internal/mfa/repository_mfa_backup_code.go:163`
```go
	result := r.DB().Model(&UserMFABackupCode{}).
		Where("backup_code_id = ? AND used = false", id).
		Updates(...)
	...
	if result.RowsAffected == 0 {
		return apperror.NewConflict("backup code already used")
	}
```

The read-compare-consume sequences that race. `internal/authn/service_sms_login.go:232` (inside a transaction, but the SELECT takes no row lock, so under READ COMMITTED both transactions see `used = false`):
```go
		otpRecord, txErr := txSmsOtpRepo.FindValid("sms", phone)
		...
		if subtle.ConstantTimeCompare([]byte(otpRecord.OTPHash), []byte(expectedHash)) != 1 { ... }
		if txErr := txSmsOtpRepo.MarkUsed(otpRecord.UserOTPID); txErr != nil { ... }
```
and the same shape, entirely outside any transaction, in:
- `internal/mfa/service_mfa.go:1647` (`verifyFactor`, method `sms`) and `:1671` (`email_otp`) — the MFA second factor;
- `internal/mfa/service_mfa.go:1261` (`VerifySMS`) and `:1456` (`VerifyEmailOTP`) — enrollment;
- `internal/user/service_account.go:1049` (`VerifyPhone`).

`FindValid` has no `FOR UPDATE` (`repository_user_otp.go:37`), and `RecordFailure` on the failure path is a separate statement, so nothing serializes the readers.

## Impact / failure scenario
- The MFA second factor delivered by SMS/email is not strictly single-use: two parallel submissions of one intercepted code yield two acr=2 sessions. An attacker who observes a code (SIM swap, shoulder-surf, malicious mail client) racing the legitimate user both get in, and the legitimate user's success masks the attack.
- On `/sms-login/verify` the same race mints two independent passwordless sessions from one code.
- On `VerifyPhone`/`VerifySMS` it is a data-integrity rather than an access issue.

The window is small (the gap between SELECT and UPDATE), so this is a race rather than a trivially repeatable replay — hence Medium and a Likely confidence pending the concurrent-request check.

## Root cause
A one-time credential's consumption was written as a state assignment rather than as a compare-and-set, and the repository returns no signal the caller could have checked.

## Recommended fix
- Make `MarkUsed` a compare-and-set: `Where("user_otp_id = ? AND used = false", id)` and return a conflict when `RowsAffected == 0`, mirroring `UserMFABackupCodeRepository.MarkUsed`.
- Have every caller treat that conflict as a verification failure (401), not a 500.
- Optionally take `FOR UPDATE` in `FindValid` when it is called inside a transaction, so the loser blocks rather than racing.

## Acceptance criteria
- [ ] `MarkUsed` updates zero rows for an already-used OTP and the caller surfaces an authentication failure.
- [ ] Two concurrent verifications of one valid code produce exactly one success.
- [ ] Every `MarkUsed` call site handles the conflict path.

## Tests to add
- `internal/notifier/repository_user_otp_test.go`: `MarkUsed` twice → second returns a conflict.
- `internal/authn/service_sms_login_test.go`: a mock repo returning the conflict makes `VerifyOTP` fail with 401 and mint no tokens.
- `tests/integration` (tag `integration`): two goroutines verifying the same code against a real DB, assert one success.

## Related
- AUN-002 / AUN-003 — the same endpoints' missing throttles.
- Backup codes (`internal/mfa`) are already correct and are the reference implementation.

## Re-audit 2026-11-28
Confidence raised to Confirmed (see header). The same read-then-unconditional-update pattern is used by every other single-use bearer value, so the fix should cover them too:
- Magic link — `internal/authn/service_magic_link.go:218-243`: plain `Find` on `is_revoked = false`, then `RevokeByUUID` (`internal/user/repository_user_token.go:80-84`, no `is_revoked = false` predicate, no RowsAffected) → one link, two sessions.
- Password reset — `internal/authn/service_reset_password.go:107-125, 222`.
- Email verification — `internal/authn/service_email_verification.go:248, 304-311`.
Fix direction stays the same: compare-and-set (`WHERE id = ? AND is_revoked = false` / `used = false`) and require RowsAffected == 1; keeps all existing lookup and expiry checks. Lookup scoping of the OTP rows is tracked separately in AUN-015.

## Fix 2026-11-28
- Done for OTP rows: `UserOTPRepository.MarkUsed` is a compare-and-set (`used = false` predicate) and returns `notifier.ErrOTPAlreadyUsed` when 0 rows change. Every caller (SMS login, MFA SMS/email enrol and second factor, phone verification, email change) maps it to 401, not 500.
- Tests: `TestUserOTPRepository_MarkUsed_AlreadyUsed`, `TestVerifyOTP_AlreadyConsumedIsUnauthorized`, `TestMFAService_VerifyFactorSMS/already_consumed_code_is_unauthorized`, `TestAccountService_VerifyPhone/already_consumed_code_is_unauthorized` (all failed before the fix).
- Left open: the re-audit's `user_tokens` consumers (magic link, password reset, email verification) still use `RevokeByUUID` without an `is_revoked = false` predicate / RowsAffected check. No concurrent real-DB test.

## Fix 2026-11-28 (user_tokens)
Commit 033df0ba. New `UserTokenRepository.ConsumeByUUID` (`internal/user/repository_user_token.go`, wired through `authn.UserTokenRepository` and `internal/app/adapters_authn_tokens.go`) runs `UPDATE … SET is_revoked = true WHERE user_token_uuid = ? AND is_revoked = false` and reports whether this call spent the token. Magic-link login, password reset and email verification spend the matched token with it before revoking the user's other tokens of that type. A concurrent request that loses gets 401 "this link or code has already been used" and its transaction rolls back.
- Tests: `TestUserTokenRepository_ConsumeByUUID`, `TestLoginWithMagicLink_AlreadySpentByConcurrentRequest`, `TestResetPasswordService_ResetPassword/token_already_spent_by_a_concurrent_reset_→_unauthorized`. The service tests fail without the fix. The reset-password revoke-error tests were adjusted, because the current token is now spent through `ConsumeByUUID`.
- Still no real-DB concurrency test.
