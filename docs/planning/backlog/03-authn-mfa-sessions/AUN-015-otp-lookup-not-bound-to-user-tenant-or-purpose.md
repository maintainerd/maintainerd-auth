# AUN-015: SMS/email one-time codes are looked up by (channel, recipient) only, so a code minted for one user, tenant or purpose verifies another

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code); exploit impact Likely — the code always reaches the holder of the number/inbox, so the risk is cross-account/cross-purpose confusion, not a direct leak |
| Mode | Both |
| Component | `internal/notifier/repository_user_otp.go`, `internal/notifier/model_user_otp.go`, `internal/authn/service_sms_login.go`, `internal/mfa/service_mfa.go` |
| Standard | OWASP ASVS v4 V2.7.x (out-of-band verifier bound to the original request); NIST SP 800-63B §5.1.3.2 |
| Found | Re-audit 2026-11-28 |

## Summary
Every SMS and email one-time code lives in one table, `user_otps`, and the verify paths find "the newest unused code for this phone/address" with `FindValid(channel, recipient)`. The row's `user_id` is never compared, the table has no tenant or purpose column, and SMS login, SMS MFA (enrolment, step-up and login second factor) all use the same channel value `"sms"`. A code issued for one purpose, user or tenant is therefore accepted by another. IDP-022 reports the same lookup for self-service phone verification; this ticket covers the authentication callers.

## Evidence
- Lookup ignores the owner — `internal/notifier/repository_user_otp.go:36-49`: `Where("channel = ? AND recipient = ? AND used = false AND expires_at > ?", …).Order("created_at DESC").First(&otp)`. A user-bound variant `FindValidByUserAndChannel` exists at `:54-67`.
- Model has no tenant or purpose — `internal/notifier/model_user_otp.go` (`UserID, Channel, Recipient, OTPHash, Metadata, ExpiresAt, Used, FailedAttempts`).
- Same `"sms"` channel written by SMS login (`internal/authn/service_sms_login.go:160-166`) and SMS MFA (`internal/mfa/service_mfa.go:1135, 1202`); read by SMS login verify (`service_sms_login.go:230`), MFA enrol verify (`service_mfa.go:1261`), login/step-up second factor (`service_mfa.go:1647`). Email OTP MFA reads `FindValid("email", addr)` (`service_mfa.go:1456, 1671`).
- `users.phone` index is not unique (`internal/platform/database/migration/029_create_users_table.go:59`) and the same number can exist in many tenants.

## Impact / failure scenario
- An SMS-MFA code sent for tenant X logs a different account into tenant Y through `/sms-login/verify` when both accounts list that number.
- A code sent as a second factor is accepted as a passwordless login code (and vice versa) — the two flows have different assurance meanings.
- Anyone can trigger an unauthenticated SMS-login send to a number; that newer row shadows the MFA code the user is typing (`ORDER BY created_at DESC`), so the user's correct code fails and the failure is charged to the wrong row (`RecordFailure`).

## Root cause
The OTP store was written for one flow keyed on the recipient and then reused by every flow without adding the owner or purpose to the key.

## Recommended fix
- Look codes up by `(user_id, channel, recipient)` — the caller always knows the user (SMS login resolves it first, MFA has it) — and add a purpose discriminator (distinct channel values such as `sms_login` / `sms_mfa`, or a `metadata.purpose` check).
- Keeps: hashing (`HashAuthorizationCode`), TTLs, the per-row `failed_attempts` limit, the single table and its cleanup job, and the flows' request/response shapes.

## Acceptance criteria
- [ ] A code minted by SMS MFA is rejected by `/sms-login/verify` and vice versa.
- [ ] A code minted for user A is rejected for user B sharing the number (same or other tenant).
- [ ] A later send for another purpose does not invalidate or shadow a pending code.

## Tests to add
- `internal/authn/service_sms_login_test.go`: an MFA-purpose row for the phone does not satisfy `VerifyOTP`.
- `internal/mfa/service_mfa_test.go`: verifyFactor("sms") ignores rows owned by another user id.
- `internal/notifier/repository_user_otp_test.go`: user-scoped lookup.

## Related
- IDP-022 — same lookup in `VerifyPhone`.
- AUN-010 — the same repository's non-atomic `MarkUsed`.
- AUN-016 — SMS login trusts an unverified phone.

## Fix 2026-11-28
- `notifier.UserOTPRepository.FindValid` now takes the owner: `FindValid(userID, channel, recipient)` (`user_id = ?` added). Tenant binding follows from the user id.
- SMS login writes/reads its own channel `sms_login`; SMS MFA keeps `sms`, so the two purposes no longer verify each other or shadow each other's newest row.
- Callers updated: `authn/service_sms_login.go`, `mfa/service_mfa.go` (enrol SMS/email, login/step-up SMS/email), `user/service_account.go` (`VerifyPhone`).
- Preserved: hashing, TTLs, `failed_attempts`, one table, request/response shapes. No migration (channel is VARCHAR(20)); SMS-login codes pending at deploy simply expire.
- Tests: `TestUserOTPRepository_FindValid_BindsUser`, `TestVerifyOTP_LooksUpCodeByOwnerAndPurpose`, `TestMFAService_VerifyFactorSMS/looks_the_code_up_by_owner_and_MFA_purpose`, `TestAccountService_VerifyPhone/looks_the_code_up_for_this_user`. All failed against the unfixed callers (overlay run).
