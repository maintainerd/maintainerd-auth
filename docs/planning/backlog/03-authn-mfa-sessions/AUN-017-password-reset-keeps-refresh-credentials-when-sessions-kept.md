# AUN-017: Password reset leaves OAuth refresh credentials alive when the tenant keeps sessions, while password change kills them

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Consistency |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_reset_password.go`, `internal/user/service_account.go` |
| Standard | OWASP ASVS v4 V3.3.3 (terminate other sessions / credentials after password change); RFC 9700 §4.14 |
| Found | Re-audit 2026-11-28 |

## Summary
The two password-changing flows disagree. Change-password revokes every refresh credential even when the tenant sets `revoke_sessions_on_password_change=false` ("a changed credential must not leave old refresh tokens spendable"). Reset-password — the recovery path for a compromised account — only revokes refresh credentials inside the same policy branch, so on such a tenant an attacker's refresh credential survives the reset.

## Evidence
- Reset: `internal/authn/service_reset_password.go:200-219` — `s.refreshRevoker.RevokeByUserID` is inside `if secpolicy.ShouldRevokeSessionsOnPasswordChange(...)`.
- Change: `internal/user/service_account.go:585-598` — `if !revokeSessions { return revokeRefreshTokens(tx) }` with the comment quoted above.

## Impact / failure scenario
Tenant keeps sessions on password change (a supported setting). Attacker phished the password and holds a refresh credential. Victim resets the password. Attacker keeps minting access tokens until the refresh credential expires.

## Root cause
The refresh-revocation fix was applied to change-password with an explicit rationale but not copied to reset.

## Recommended fix
Move the `refreshRevoker.RevokeByUserID` call in reset outside the policy branch, mirroring change-password. Keeps: the tenant's choice about session rows (`revoke_sessions_on_password_change`), the single transaction, and the fail-closed error.

## Acceptance criteria
- [ ] With `revoke_sessions_on_password_change=false`, reset revokes all refresh credentials and leaves session rows alone.
- [ ] With the default, behaviour is unchanged.

## Tests to add
- `internal/authn/service_reset_password_test.go`: policy off → `RevokeByUserID` still called once, session revoke not called.

## Related
- AUN-018 — trusted devices also survive reset.

## Fix 2026-11-28
- `service_reset_password.go`: the refresh-token revoke moved out of the `revoke_sessions_on_password_change` branch, so a reset always kills OAuth refresh credentials (as password change already does). Session revocation still follows the tenant setting.
- Test: `TestResetPassword_RevokesRefreshTokensEvenWhenSessionsKept` (failed for the `false` setting before the fix).
