# AUN-018: "Trusted device" MFA skips survive password reset, password change and MFA reset

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/mfa/service_mfa.go`, `internal/authn/service_reset_password.go`, `internal/user/service_account.go` |
| Standard | OWASP ASVS v4 V2.5.x / V3.3.3; NIST SP 800-63B §6.1.2.3 (re-bind after loss/compromise) |
| Found | Re-audit 2026-11-28 |

## Summary
A browser marked "trusted" skips the second factor for `trusted_device_period_days`. The rows are removed only when that browser logs out with `forget_device=true` or when a user/admin deletes one device by id. Nothing removes them when the password is reset or changed, or when an admin or the user resets MFA — the events that mean "assume the old credentials are compromised".

## Evidence
- Only removal paths: `RevokeTrustedDeviceByToken` (`internal/mfa/service_mfa.go:1856-1866`, called from `internal/authn/service_login.go:1372-1379`) and the per-device delete handlers (`internal/user/handler_user_trusted_device.go:104-140, 209-262`).
- Reset: `internal/authn/service_reset_password.go:64-245` — no trusted-device call.
- Change password: `internal/user/service_account.go:585-612` — none.
- MFA admin/self reset: `internal/mfa/service_mfa.go:869-885, 954-978, 1021-1037` — only factor rows.
- Validity check used at login: `service_mfa.go:1769-1792` (user + tenant + hash + expiry).

## Impact / failure scenario
A user's phone (their TOTP/SMS factor) is stolen together with a laptop the attacker had marked trusted. The admin resets the user's MFA and the user resets their password. If the attacker ever learns the new password, the trusted laptop still skips MFA. Same after an account-takeover clean-up.

## Root cause
Trusted devices were added as their own table and the credential-reset flows were never taught to clear them.

## Recommended fix
Soft-delete every `user_trusted_devices` row for the user inside the reset, change-password and MFA-reset transactions (a `RevokeAllForUser(userID)` on the mfa service). Keeps: the trust window, the per-device list and delete UI, ordinary logout keeping trust, and `forget_device`.

## Acceptance criteria
- [ ] After reset/change password or any MFA reset, a previously trusted browser is challenged for MFA.
- [ ] Ordinary logout still keeps trust.

## Tests to add
- `internal/authn/service_login_trusted_device_test.go`: trust, reset password, login → MFA challenge.
- `internal/mfa/service_trusted_device_test.go`: `AdminResetMFA` clears trust rows.

## Related
- AUN-014 — trusted-device row keyed without tenant.
- AUN-017 — reset leaves refresh credentials.

## Fix 2026-11-28
- New `mfaService.RevokeAllTrustedDevices` (on the `MFAService` interface) soft-deletes all of a user's `user_trusted_devices` rows. Called by `AdminResetMFA`, `AdminResetMFAMethod` and `SelfResetMFA`.
- Password reset: `authn.SetResetTrustedDeviceRevoker` (wired in `internal/app/services.go` with the MFA service) runs inside the reset transaction.
- Password change: `user/service_account.go` soft-deletes the rows in the same transaction as the refresh-token revoke, on every success path.
- Preserved: trust window, per-device list/delete, ordinary logout keeping trust, `forget_device`.
- Tests: `TestResetPassword_RevokesTrustedDevices`, the success cases of `TestMFAService_AdminResetMFA`, `TestMFAService_AdminResetMFAMethod`, `TestMFAService_SelfResetMFA`, and `TestAccountService_ChangePassword_*` (all failed before the fix).
