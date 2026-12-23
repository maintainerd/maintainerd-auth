# AUN-026: `POST /users/{id}/unlock` answers success but the account stays locked

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `internal/user/service_user_audit.go:150-175` (clears the username and email keys), `internal/authn/service_login_lockout.go:35` (`lockoutUserKey`: the login locks on `uid:<id>`), `internal/platform/security/security.go` (limiter lock keyed by the identifier as typed) |
| Standard | Admin remediation works (docs/qa/README.md case A, C-USR lockout) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The unlock endpoint clears the DB lockout rows for the user's username and email. Since AUN-013 the login records and checks the failures under the account key `uid:<id>` and also under the limiter's own lock for the identifier as typed. Neither is cleared, so the person stays locked after "Account unlocked successfully".

## Evidence
- Case I-LGN-31: five wrong passwords, admin `POST /users/{id}/unlock` → 200, then the right password from another IP: 429 "account is locked for 30m0s…" (typed as email: 401 `account_locked`).

## Impact / failure scenario
An administrator cannot lift a lockout; the person waits out the full duration (30 minutes by default, up to the maximum with progressive lockout) or goes through a password reset that also does not clear it (AUN-013 note).

## Recommended fix
Clear every key the login can lock on: `uid:<id>`, the username, the email, and the limiter lock and counters for both typed forms. Add an integration test: lock → unlock → sign in.

## Acceptance criteria
- [ ] After an admin unlock the right password signs in, typed as username and as email.
- [ ] Case I-LGN-31 passes without `knownBug`.

## Tests to add
- Remove `knownBug('AUN-026', …)` from I-LGN-31 in `web/e2e/tests/identity/sign-in/protection.spec.ts`.

## Fix 2026-12-23
- `UnlockUser` clears the account key `uid:<id>`, the username and the email (as stored and lower-cased) in the DB lockout, and the limiter's lock and counters for each typed form in the tenant's scope and the unscoped one. `security.AccountLockoutKey` is the one definition of the account key.
- Tests: `TestUserService_UnlockUser` (limiter keys), integration `TestAdminUnlock_LockedUserSignsInAtOnce` (lock, unlock, sign in typed as username and email). I-LGN-31 no longer carries `knownBug`.
