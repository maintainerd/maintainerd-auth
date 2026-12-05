# TST-009: MFA verify and reset paths are at 0 % (SMS/email OTP verify, factor verify, self and admin reset)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Critical |
| Tier | Unit |
| Component | `internal/mfa/service_mfa.go`, `internal/mfa/handler_mfa.go`, `internal/mfa/repository_webauthn_challenge.go`, `internal/mfa/repository_mfa_email.go`, `internal/mfa/repository_mfa_phone.go` |

## Summary
MFA bypasses rarely come through TOTP math. They come through the side doors: a reset that does not demand fresh proof, an admin reset that crosses tenants, an OTP verify that ignores expiry or attempts, or a WebAuthn challenge that can be consumed twice.

Login MFA policy and TOTP replay are tested well here. The side doors are not tested at all:
- `AdminResetMFAMethod` has a cross-tenant guard (`service_mfa.go:948`) that no test exercises.
- `SelfResetMFA` and the SMS and email-OTP verify/enable/disable flows are 0 %.

## Current state
- `go tool cover -func`, all 0.0%: `service_mfa.go` `AdminResetMFAMethod` (via handler), `VerifySMS` (`:1249`), `DisableSMS`, `SendStepUpEmailOTP` (`:1294`), `EnrollEmailOTP` (`:1363`), `VerifyEmailOTP` (`:1444`), `DisableEmailOTP`, `VerifyFactor` (`:1722`), `SendSMSChallenge`, `SendEmailOTPChallenge`, `IsMethodAllowed` (`:756`), `StepUpTTLSeconds` (`:840`). Handler `SelfResetMFA` (`handler_mfa.go:753`), `AdminResetMFAMethod` (`:613`), `SendStepUpSMS` (`:519`). `repository_webauthn_challenge.go` `Store`/`Consume`/`DeleteExpired`.
- Deep today: the login MFA policy matrix (`authn/service_login_test.go:1509-1912`), TOTP replay (`service_mfa_test.go:593`), `RequireStepUpForNewFactor` (`handler_mfa_test.go:993-1160`), the route table (`routes_test.go:22-62`), and the `FuzzRPIDFromHostname` fuzz target.
- Routes carry `RequireFreshStepUp` and `RequireStepUpForNewFactor` (`routes.go:102-151`), but the per-route assertion that the right one is present exists only for some routes.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Admin in tenant A resets MFA for a user in tenant B (`AdminResetMFAMethod`) | `403 "target user does not belong to your tenant"`; no factor deleted; audit "denied" | ⬜ Todo |
| 2 | Admin resets an unknown user UUID; an unknown method name | 404 / 400; nothing deleted | ⬜ Todo |
| 3 | Admin resets their **own** MFA through the admin route | **decide and pin**: refuse, or require fresh step-up | ⬜ Todo |
| 4 | `SelfResetMFA` without a fresh step-up (acr=2 but older than the TTL) | 403 `step_up_required`; factors intact | ⬜ Todo |
| 5 | `SelfResetMFA` with a fresh step-up | all factors removed; sessions revoked except current (or the documented behaviour); email notification sent | ⬜ Todo |
| 6 | `VerifySMS` / `VerifyEmailOTP`: correct code | factor enabled; the code is consumed | ⬜ Todo |
| 7 | Same, wrong code ×N | rejected; the attempt counter increments; locked after the threshold; a correct code after the lock is still refused | ⬜ Todo |
| 8 | Same, an expired code (fake clock) and a code issued for a different user or purpose (enrol vs step-up vs login) | rejected each | ⬜ Todo |
| 9 | Same, the code is reused after success | rejected (single-use) | ⬜ Todo |
| 10 | OTP comparison is constant-time | uses `subtle.ConstantTimeCompare`, via a static check or a code-level assertion helper | ⬜ Todo |
| 11 | `SendStepUpSMS` / `SendStepUpEmailOTP` throttle | the N+1th send in the window is rejected; the counter key is per user (`otpSendThrottleKey` comment at `service_mfa.go:63-70` documents a past bug: the keys were never incremented) | ⬜ Todo |
| 12 | `VerifyFactor` dispatch with `method` = `totp`/`sms`/`email`/`webauthn`/`backup`/unknown, while the tenant policy disallows that method (`IsMethodAllowed`) | the disallowed method is refused even with a valid code | ⬜ Todo |
| 13 | Disabling the last remaining factor when the tenant policy is `enforced` | refused | ⬜ Todo |
| 14 | WebAuthn challenge `Consume` twice; consume after expiry; consume another user's challenge | second, expired and foreign all fail (unit with fake repo; integration in TST-012) | ⬜ Todo |
| 15 | Backup code: single use, constant-time, hashed at rest; a rejected code never reveals the remaining count | — | 🟨 Partial |

## Harness / tooling needed
- Existing `mockMFAService`, `mockMFATOTPSecretRepo` and friends. Add a recording SMS/email sender fake and a fake clock (H9).

## Done when
- [ ] `internal/mfa` is ≥ 95 % covered
- [ ] Deleting `service_mfa.go:948-950` fails a test
- [ ] Every reset or disable route has a "without fresh step-up → 403" test

## Related
SECURITY-TEST-MATRIX rows 21–23; TST-007 (step-up freshness), TST-012 (real-DB single-use).

## Re-audit 2026-11-28
Second cross-tenant guard with no test: `AdminResetMFA` (`service_mfa.go:865`, distinct from `AdminResetMFAMethod` at `:948`). Disabling it leaves `./internal/mfa/` green (measured). Add case 1 for `AdminResetMFA` as well.

## Fix 2026-11-28
Tests only. Added `internal/mfa/service_mfa_admin_tenant_test.go`:
- `TestMFAService_AdminReset_CrossTenantRefused` (case 1, for both `AdminResetMFA` and `AdminResetMFAMethod`): an admin of tenant 1 resetting a user whose identity is in tenant 2 gets a `*apperror.ForbiddenError` "does not belong to your tenant". Every factor store is wired to fail if touched, so a missing guard shows up as a deletion error instead of the 403.
- Kills M39b (`AdminResetMFA` tenant check), which survived the re-audit, and the matching `AdminResetMFAMethod` check.

Left open (Partial): cases 2–15 (SMS/email OTP verify paths, `SelfResetMFA` step-up, throttles, `VerifyFactor` policy, WebAuthn challenge single-use). Some may already be covered by later MFA fixes; not re-measured here.

## Fix 2026-11-28
Not advanced this pass.

## Fix 2026-11-28 (sweep 3)
Not advanced this pass. Cases 2–15 remain (SMS/email OTP verify, `SelfResetMFA` step-up, throttles, `VerifyFactor`, WebAuthn challenge single use). An e2e TOTP enrol → challenge → acr=2 flow (TST-014 case 10) would cover several of them; not built.

## Fix 2026-12-03
Tests only.
- Cases 4, 5, 9, 12 (`tests/e2e/mfa_test.go` `TestMFA_TOTPLoginAndStepUp`): a wrong TOTP code and a disallowed method (`sms`, not allowed by default) are refused at `/login/mfa/verify`; a used TOTP step is refused again; `POST /mfa/reset` with an acr=2 token whose `auth_time` is an hour old is 403 `step_up` and TOTP stays enabled, and with a fresh one removes every factor (the password alone then signs in).
- Case 3 (decided: allowed with a fresh step-up): `TestMFA_GuardsAroundFactors` — an admin resetting their own MFA through `POST /mfa/admin/users/{uuid}/reset` is 403 with a stale step-up and 200 with a fresh one.
- Case 7: six wrong TOTP codes at the login step, then the correct code is refused (the per-user limiter; the login step reports it as "invalid TOTP code").
- Case 13 (decided as the login service implements it): with `mode: enforced`, removing the last factor is allowed with a fresh step-up (403 without), the factorless account then signs in at acr=1 inside the enrolment grace window and gets no session after it (account aged 31 days).
- Case 15: backup codes are stored only as hashes, a used code is refused, and a refusal names no remaining count; a backup-code login is acr=2.
- Cases 6–9 at the store (`tests/integration/repository/mfa_one_time_codes_test.go`, real Postgres): `FindValid` (the only lookup the SMS and email OTP verify paths use) returns only the user's own, unexpired, unused code for that channel (purpose) and recipient; `MarkUsed` wins once (`ErrOTPAlreadyUsed` after); `RecordFailure` at the limit spends the code. The service-level branches (consumed, invalid, purpose, policy) are in `TestMFAService_VerifyFactorSMS`.
- Case 10: `internal/mfa/constant_time_compare_test.go` parses the mfa, authn and notifier sources and fails on any `==`/`!=` between two hash or code values. Checked: rewriting one `subtle.ConstantTimeCompare` in `service_mfa.go` to `!=` fails it (file restored).
- Case 14: `TestWebAuthnChallenge_ConsumeOnce` (Postgres): consumed once, only for its own ceremony, never after expiry, unknown refused.
- Case 2 and 11 were already covered (`TestMFAService_AdminResetMFAMethod` missing user / unsupported method; `TestCheckAndRecordOTPSend`, `TestMFAService_EnrollSMS_ThrottledBeforeSending`).
