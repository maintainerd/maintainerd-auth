# AUN-013: The account-lockout counter is keyed on the identifier exactly as typed, so username and email are two separate budgets for one account

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Best practice |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_login.go`, `internal/authn/repository_user_lockout.go`, `internal/authn/service_reset_password.go` |
| Standard | OWASP ASVS v4 V2.2.1; NIST SP 800-63B §5.2.2 (throttle must be per-account) |

## Summary
Login accepts either a username or an email and resolves both to the same account, but the lockout record is keyed on the literal string the attacker submitted. Guessing against `alice` and against `alice@example.com` therefore consumes two independent `max_failed_attempts` budgets for one account. A related inconsistency: password reset clears the Redis counter under a key shape no writer ever uses.

## Evidence

The lookup accepts either form — `internal/authn/service_login.go:142`
```go
func findLoginUser(repo UserRepository, usernameOrEmail string, tenantID int64) (*User, error) {
	user, err := repo.FindByUsernameAndTenantID(usernameOrEmail, tenantID)
	if err == nil && user != nil { return user, nil }
	if strings.Contains(usernameOrEmail, "@") {
		emailUser, emailErr := repo.FindByEmailAndTenantID(usernameOrEmail, tenantID)
```

…while the counters are keyed on the raw submission — `internal/authn/service_login.go:231`
```go
	rateLimitIdentifier := fmt.Sprintf("%d:%s", tenantIDForRL, usernameOrEmail)
```
and the DB lockout uses the same raw value — `:262` / `:327`
```go
	if err := s.checkLockout(ctx, tenantIDForRL, usernameOrEmail, lockoutPolicy); err != nil { ... }
	...
	s.recordLockoutFailure(ctx, tenantIDForRL, usernameOrEmail, lockoutPolicy)
```
which becomes the row key — `internal/authn/repository_user_lockout.go:66`
```go
	seed := UserLockout{TenantID: tenantID, Identifier: identifier}
```

The reset path clears a third key shape that nothing writes — `internal/authn/service_reset_password.go:277`
```go
	security.ResetFailedAttempts(user.Email)
```
(no tenant prefix, so it cannot match `"<tenantID>:<identifier>"`).

Case variants do *not* multiply the budget further, because `FindByUsernameAndTenantID`/`FindByEmailAndTenantID` are case-sensitive and a mismatched case simply fails to find the user (see AUN-005) — but that is an accident of another defect, not a control.

## Impact / failure scenario
An attacker gets 2× the configured `max_failed_attempts` against any account whose username and email they both know (the common case for a B2B tenant where the username *is* the email prefix). The tenant's configured lockout threshold is therefore not the threshold that actually applies. A locked-out victim who was locked under one alias can still be attacked under the other, and the lockout notification (`NotifyUserOnLockout`) fires per alias, producing duplicate alerts.

Conversely, once a fix resolves the identifier to a user id, the "locked under one alias, open under the other" asymmetry disappears — but note the deliberate trade-off recorded in the DoS direction: keying on a resolved user id makes it marginally easier for an attacker to lock a known victim out, which is why the policy knobs (`auto_unlock`, `lockout_duration`, `progressive_lockout`) exist.

## Root cause
The throttle identity was taken from the request rather than from the resolved principal, because the lockout check deliberately runs *before* the user lookup (so an unknown account is still metered).

## Recommended fix
- Keep the pre-lookup check on the submitted identifier (it is what meters unknown accounts), but *also* record and check against a canonical key once the user resolves: `"<tenantID>:uid:<user_id>"`. Record a failure against both; treat either being locked as locked.
- Canonicalize the submitted identifier before use (trim + lower-case) so the two tiers agree once AUN-005 lands.
- Fix `service_reset_password.go:277` to clear the canonical key (or remove the call — it is a no-op today either way; see AUN-002).

## Acceptance criteria
- [ ] N failures split across the username and the email form lock the account at N total, not 2N.
- [ ] An unknown identifier is still metered (no user enumeration via differing lockout behaviour).
- [ ] A successful login or a password reset clears both the submitted-identifier and the canonical counters.

## Tests to add
- `internal/authn/service_login_lockout_test.go`: alternating username/email failures reach the lock at `max_failed_attempts` total.
- `internal/authn/service_login_lockout_test.go`: an unknown identifier still records a failure.
- `internal/authn/service_reset_password_test.go`: reset clears the canonical lockout key.

## Related
- AUN-002 — the Redis half of this throttle never fires at all today.
- AUN-005 — identifier canonicalization is the shared prerequisite.

## Re-audit 2026-11-28
Still valid. Extra point: a password reset never clears the DB lockout row either — login checks `lockoutRepo.IsLocked(tenantID, identifier)` (`internal/authn/service_login.go:262, 1442-1457`) and only a successful login calls `ClearLockout` (`:1495-1502`). A user under a permanent lock (`auto_unlock=false`, `internal/authn/repository_user_lockout.go:56-60`) who successfully resets their password is still locked. Open question before fixing: is a reset meant to unlock (NIST 800-63B §5.2.2 allows recovery to unlock)? If yes, clear the lockout rows for the user's username and email in the reset; if not, delete the dead `ResetFailedAttempts(user.Email)` call so the code stops implying it does.

## Fix 2026-11-28
- Login keeps the pre-lookup check on the identifier as typed (unknown accounts stay metered) and, once the account resolves, also checks and charges an account key `uid:<user_id>`. Username and email failures share one budget. A successful login clears both keys. The lockout notification fires at most once per failure.
- Owner decision "password reset clears the lockout": a successful reset clears the DB lockout (`authn.SetResetLockoutRepository`, wired in `internal/app/services.go`) and the Redis counter for the account key, username and email, including a permanent lock. This replaces the dead `ResetFailedAttempts(user.Email)` call.
- Not done: lower-casing the identifier (waits on AUN-005).
- Note: once the account key locks, a known account answers "locked" while an unknown one needs N failures per typed identifier. This is the trade-off the ticket accepts.
- Tests: `TestLoginPublic_LockoutBudgetSharedAcrossUsernameAndEmail`, `TestResetPassword_ClearsLockout` (both failed before the fix).
