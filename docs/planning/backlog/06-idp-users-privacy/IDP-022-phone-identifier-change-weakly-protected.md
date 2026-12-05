# IDP-022: The phone number — an SMS sign-in identifier — can be changed without step-up or notice, and phone OTP verification is not bound to the requesting user

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_account.go` (`SendPhoneVerification`, `VerifyPhone`, `VerifyEmailChange`, `ChangeUsername`), `internal/user/routes.go`, `internal/notifier/repository_user_otp.go` |
| Standard | OWASP ASVS V2.5 / V3.3 (re-authenticate and notify on credential/identifier change; invalidate other sessions); NIST SP 800-63B §6.1.2.3 |

## Summary
Email change requires the policy step-up and notifies the old address; phone change does neither, although SMS login resolves users by `users.phone`. A hijacked low-assurance session can therefore repoint the account's phone to an attacker-controlled number and keep signing in by SMS after the session is revoked. Additionally, `VerifyPhone` looks the OTP up by `(channel, recipient)` only — not by the calling user — so any authenticated user (any tenant) can burn another user's pending phone-verification OTP with wrong guesses, and two users verifying the same number consume each other's codes. Neither phone, email nor username self-service changes revoke the user's other sessions.

## Evidence
`internal/user/routes.go:58-68` — email change carries `sensitiveActionStepUp`; the phone routes do not ("no step-up required").
`internal/user/service_account.go:1045-1068`
```go
otpRecord, lerr := s.smsOtpRepo.FindValid(phoneVerifyChannel, phone)
...
if subtle.ConstantTimeCompare(...) != 1 {
	_ = s.smsOtpRepo.RecordFailure(otpRecord.UserOTPID, phoneVerifyMaxFailed)
	...
if _, err := s.userRepo.UpdateByID(userID, map[string]any{
	"phone":             phone,
	"is_phone_verified": true,
```
`internal/notifier/repository_user_otp.go:37-42` — `Where("channel = ? AND recipient = ? AND used = false AND expires_at > ?", …)`; a user-scoped variant `FindValidByUserAndChannel` exists (`:55-60`) but is not used here.
SMS login keys on the phone: `internal/authn/service_sms_login.go:124` (`FindByPhoneAndTenantID`).
`VerifyPhone` sends no notice to the previous number; and there is no session revocation in `VerifyPhone`, `VerifyEmailChange` (`service_account.go:308-425`, which does notify the old email) or `ChangeUsername` (`:426-477`), whereas the admin paths revoke live credentials.
`SendPhoneVerification` (`:986-1040`) has no per-user throttle (SMS pumping limited only by tenant/IP rate limits).

## Impact / failure scenario
Session hijack → persistent account takeover via SMS login; targeted denial of a victim's phone verification; SMS cost abuse.

## Root cause
Phone was treated as a profile attribute ("like MFA SMS enroll") rather than as a sign-in identifier, and the OTP repository lookup used for MFA enrolment was reused without user binding.

## Recommended fix
1. Gate `/phone/send-verification` and `/phone/verify` with the same `sensitiveActionStepUp` as email change.
2. Use `FindValidByUserAndChannel(userID, channel)` and also compare `recipient == phone`.
3. On successful phone/email/username change: notify the previous contact point, emit an auth event, invalidate the user-context cache and revoke other sessions (configurable, default on).
4. Add a per-user throttle on `SendPhoneVerification`; consider uniqueness of verified phones per tenant (SMS login ambiguity).

## Acceptance criteria
- [ ] Phone change requires step-up where email change does.
- [ ] A user cannot consume or burn another user's phone OTP.
- [ ] Identifier changes notify the old contact point and revoke other sessions.

## Tests to add
- `service_account_test.go`: `VerifyPhone` by user B against user A's pending OTP → not found, A's OTP failure count unchanged.
- Route test: phone endpoints carry the step-up middleware.
- Session revocation on `VerifyEmailChange`/`VerifyPhone`/`ChangeUsername`.

## Related
- Area 03 (authn/MFA/sessions) — SMS login and step-up policy.
- IDP-005 (admin-side identifier changes).

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Re-verified.** Recommendation 2 (user-bound OTP lookup) was already fixed in `d9d109df`: `UserOTPRepository.FindValid(userID, channel, recipient)`.
**Changed (recommendation 1, branch `worktree-agent-a0cc963cf0d85887d`, commit `5ddbbf22`).** `POST /account/phone/send-verification` and `/account/phone/verify` carry the same policy step-up as the email change. The identity SPA's API client already answers `step_up_required` globally.
**Test** (fails without the fix): `TestAccountRoute_IdentifierChangesRequireStepUp`.
**Left open.** Recommendation 3 (notify the previous phone/email, revoke other sessions on phone/email/username change) and 4 (per-user throttle on `SendPhoneVerification`, verified-phone uniqueness).

## Fix 2026-11-28 (sweep 4)
- A verified email change, a username change and a phone verification now revoke the account's other sessions (`revokeOtherSessionsAfterIdentifierChange`): the caller's session (JWT `sid`) stays; without a caller session nothing is revoked, so the user is never signed out of the browser they used. It follows the tenant switch `revoke_sessions_on_password_change` (default on), which makes it configurable as the ticket asks. New revoke reason `identifier_change` (constant + `chk_user_sessions_revoked_reason`).
- Per-user throttle: `SendPhoneVerification` sends at most one code per user per minute; a second request answers 429 with `Retry-After` (`apperror.TooManyRequestsError`).
- The previous email is already notified (`notifyPreviousEmailOfChange`).
- Migration: `047_create_user_sessions_table.go` CHECK gains `'identifier_change'`. Existing dev DB: `ALTER TABLE user_sessions DROP CONSTRAINT chk_user_sessions_revoked_reason, ADD CONSTRAINT chk_user_sessions_revoked_reason CHECK (revoked_reason IS NULL OR revoked_reason IN ('logout','admin_revoke','password_change','password_reset','mfa_change','session_expired','concurrent_limit','suspicious_activity','user_revoke','role_change','user_deleted','identifier_change'));`
- Tests: `TestAccountService_ChangeUsername/success_revokes_the_other_sessions`, `TestAccountService_SendPhoneVerification/a_code_sent_within_the_last_minute_is_throttled`. Both fail on the old code.
- Left open: an SMS to the previous phone (needs an SMS template) and uniqueness of verified phones per tenant (schema/product decision).

## Fix 2026-12-03
- Phone and username changes email the account holder (`NoticePhoneChanged` after `VerifyPhone`, `NoticeUsernameChanged` after `ChangeUsername`) through the same `email.SendSecurityNotice`. The email is the out-of-band channel an attacker who moved the phone does not hold. We do not SMS the previous number: there is no SMS security template, and neither Keycloak nor Cognito does it.
- Verified-phone uniqueness: `uq_users_tenant_verified_phone UNIQUE (tenant_id, phone) WHERE deleted_at IS NULL AND phone IS NOT NULL AND is_phone_verified` (in `029_create_users_table.go`). Self-service `VerifyPhone` and admin `VerifyPhone` answer 409 when another account in the tenant already verified that number. Unverified numbers may still repeat.
- DB: `CREATE UNIQUE INDEX uq_users_tenant_verified_phone ON users (tenant_id, phone) WHERE deleted_at IS NULL AND phone IS NOT NULL AND is_phone_verified;` (fails if a dev DB already holds duplicates).
- Tests: `TestAccountService_IdentifierChangesNotifyTheOwner/{username_change,phone_verified,a_phone_another_account_verified_is_a_conflict}`.
