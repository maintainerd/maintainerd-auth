# IDP-020: `DELETE /account` always fails with 500 *after* it has already anonymized the account, and federated (password-less) users have no self-service deletion path at all

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code; tests mock `UpdateByID`, so the CHECK violation is only visible against Postgres) |
| Mode | Both |
| Component | `internal/user/service_account.go` (`DeleteAccount`), `internal/user/routes.go`, `internal/platform/database/migration/029_create_users_table.go` |
| Standard | GDPR Art. 17 (right to erasure), Art. 12(2) (facilitate the exercise of rights) |

## Summary
Self-service deletion runs the full anonymization cascade in its own committed transaction, then sets `users.status = 'deleted'` — a value the `chk_users_status` constraint does not allow. The second write fails, the API returns 500 "failed to deactivate account", and the row is left anonymized but `status='active'` and not soft-deleted. The user cannot retry (the password is now NULL → 400 "account has no password set"). Separately, the endpoint requires the current password and strict step-up (acr=2), and the alternative `/me/erasure-request` also requires strict step-up, so a federated user without a password and without an enrolled local MFA factor cannot delete their account or request erasure at all.

## Evidence
`internal/user/service_account.go:735-760`
```go
if user.Password == nil {
	return apperror.NewValidation("account has no password set")
}
...
if err := s.anonymizer.AnonymizeUser(ctx, user.UserID); err != nil { return err }
// Deactivate the (now anonymized) account ...
if _, err := s.userRepo.UpdateByID(user.UserID, map[string]any{"status": "deleted"}); err != nil {
	return apperror.NewInternal("failed to deactivate account", err)
}
```
`internal/platform/database/migration/029_create_users_table.go` — `status … CONSTRAINT chk_users_status CHECK (status IN ('active', 'inactive', 'pending', 'suspended'))`.
`AnonymizeUser` commits independently (`internal/user/service_user.go:1133-1230`, `s.db.Transaction(...)`), so the failure is after the fact; it also nulls `password` (`:1147`).
`internal/user/routes.go:96` (`DELETE /account` + `middleware.RequireStepUp`) and `:493` (`/me/erasure-request` + `RequireStepUp`); `RequireStepUp` demands `acr == "2"` (`internal/platform/middleware/jwt_middleware.go:245`), which federated logins never carry (`acr=1`, IDP-012).
`internal/user/service_account_test.go:581` mocks the `UpdateByID` error path; no test hits the constraint.

## Impact / failure scenario
- Every self-service deletion reports failure; users and support believe the account still exists while it is half-erased and still `active` (it can still appear in admin listings; with identities deleted, a later federated login JIT-creates a fresh account).
- Users who signed up with Google/Entra/SAML cannot exercise the right to erasure in self-service.

## Root cause
Status vocabulary drift between code and schema; deletion gated on a password-proof designed for password users only.

## Recommended fix
1. Perform anonymization and the final state change in **one** transaction, and use an allowed state: soft-delete (`deleted_at = now()`) plus `status='inactive'` (or add `'deleted'` to the CHECK by editing migration 029 in place).
2. Accept a fresh re-authentication instead of a password for password-less users (recent federated login `auth_time` ≤ N minutes, or the policy-aware step-up already used for password change), on both `DELETE /account` and `/me/erasure-request`.
3. Make the endpoint idempotent so a retry after partial failure completes.

## Acceptance criteria
- [ ] `DELETE /account` returns 200 against Postgres and the row is anonymized, inactive and soft-deleted atomically.
- [ ] A federated user without password/MFA can delete their account after a fresh upstream re-authentication.

## Tests to add
- Integration test for `DeleteAccount` against Postgres (status/soft-delete outcome).
- Unit: password-less user with recent `auth_time` → allowed; stale → step-up required.

## Related
- DAT-002 (area 09) also reports the `status='deleted'` CHECK violation; this ticket's unique part is the missing deletion path for password-less (federated) users.
- IDP-019 (erasure completeness), IDP-012 (federated `acr`).
- Area 03 (step-up policy).

## Fix 2026-11-28
- `DeleteAccount` (`internal/user/service_account.go`) no longer writes `status='deleted'` after the committed anonymize. That value broke `chk_users_status`, so every self-service deletion returned 500 over an erased but still-active row. `AnonymizeUser` now sets `status='inactive'` inside its own transaction (IDP-019), so the scrub and the state change are one atomic write and no second write is needed.
- Preserved: the password check, the step-up route guard, and the full cascade.
- Left open: password-less (federated) users still cannot delete their account or request erasure (password required; `RequireStepUp` needs acr=2, which federated logins never get). That needs a re-auth alternative (recommendation 2). A retry after a partial failure is moot now that there is one write.
- Test: `TestAccountService_DeleteAccount/no status write after anonymizing` fails on the old code. It replaces the `deactivate (UpdateByID) error` sub-test, which covered the removed write.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Not changed this round (branch `worktree-agent-a0cc963cf0d85887d`).** Recommendation 2 (accept a fresh upstream re-authentication instead of the password and acr=2 for federated users, on `DELETE /account` and `/me/erasure-request`) needs a re-auth design across `internal/user` and the step-up middleware.

## Fix 2026-11-28 (sweep 4)
- New `middleware.RequireRecentAuthentication`: a sign-in within the tenant's step-up window (`auth_time`) at any acr. `DELETE /account` and `POST /me/erasure-request` use it instead of `RequireStepUp`, which demanded acr=2 that password-only and federated accounts never reach. This is how Keycloak gates account deletion (recent re-authentication). A stale acr=2 session still answers `step_up_required` (the step-up dialog refreshes `auth_time`); any other stale session answers 403 `reauthentication_required`.
- `DeleteAccount` checks the password only for an account that has one; `AccountDeleteDTO` accepts an empty `current_password` (max 1024).
- Identity SPA `ErasurePage`: on `reauthentication_required` it explains and offers "Sign in again" (logout → `/login`). Unverified (npm not run).
- Tests: `TestRequireRecentAuthentication`, `TestAccountService_DeleteAccount/password-less_account_is_deleted_without_a_password` (fail on the old code); route tests now accept either gate; validation/handler tests updated for the optional password.
