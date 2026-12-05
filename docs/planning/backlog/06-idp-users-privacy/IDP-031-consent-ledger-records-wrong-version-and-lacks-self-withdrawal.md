# IDP-031: Consent withdrawal records the *oldest* policy version, attributes an admin's IP/UA to the user, and users cannot view or withdraw their own consents

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Spec compliance |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/user/service_user_consent.go`, `internal/user/repository_user_consent.go`, `internal/user/routes.go`, `internal/user/handler_user_consent.go` |
| Standard | GDPR Art. 7(1) (demonstrate consent), Art. 7(3) (withdrawal as easy as giving consent) |

## Summary
The consent ledger is append-only (good), but `Withdraw` iterates the user's consents ordered newest-first and keeps overwriting `version`, so the withdrawal row carries the version of the **oldest** grant. Admin withdrawal (`POST /users/{uuid}/consents/withdraw`) stores the admin's IP and user agent on the user's row with no actor field, so the ledger cannot show who withdrew. Self-service exposes only `POST /account/consent` (record); there is no self-service list or withdraw endpoint. `policy_version` is free text with no length validation (DB column limit → 500).

## Evidence
`internal/user/service_user_consent.go:66-74`
```go
version := "n/a"
if existing, err := s.repo.FindByUserID(userID); err == nil {
	for _, c := range existing {
		if c.ConsentType == consentType && c.PolicyVersion != "" {
			version = c.PolicyVersion       // last iteration wins
		}
	}
}
```
`internal/user/repository_user_consent.go:33-35` — `Order("created_at DESC")`.
`internal/user/routes.go:125-127` (self: record only) vs `:393-398` (admin: list + withdraw).

## Impact / failure scenario
The ledger misstates which policy version was withdrawn and cannot attribute admin actions, weakening its value as proof of consent; users must contact an admin to withdraw.

## Root cause
Loop written assuming ascending order; admin and self paths share a signature without an actor.

## Recommended fix
Break on the first match (newest) or query `ORDER BY created_at DESC LIMIT 1` by type; add `actor_user_id`/`source` columns (edit migration 045 in place) and record the admin as actor rather than as the subject's network data; add `GET /account/consents` and `POST /account/consents/withdraw`; validate `consent_type` against an allow-list and `policy_version` length.

## Acceptance criteria
- [ ] Withdrawal rows carry the latest granted version.
- [ ] Admin withdrawals are attributed to the admin.
- [ ] Users can list and withdraw their own consents.

## Tests to add
- `service_user_consent_test.go`: two grants v1, v2 → withdrawal records v2.
- Handler tests for the new self-service endpoints and validation.

## Related
- IDP-021 (export should include consents), IDP-019.

## Fix 2026-11-28 (isolated fixer, `worktree-agent-a0cc963cf0d85887d`)
**Changed (branch `worktree-agent-a0cc963cf0d85887d`, commit `5ddbbf22`).**
- `Withdraw` takes the newest accepted grant's version (break on the first match; the repo orders newest first).
- `user_consents.actor_user_id` (migration 045 in place, model): an admin withdrawal records the admin; NULL means the subject. IP/UA are the writer's.
- Self-service `GET /account/consents` and `POST /account/consents/withdraw` (`UserConsentHandler.GetMyConsents`/`WithdrawMyConsent`).
- `policy_version` is capped at 50 (the column size); `consent_type` uses one allow-list helper.
**Tests** (the version test fails without the fix): `TestUserConsentService_Withdraw_RecordsLatestVersionAndActor`, `TestUserConsentHandler_SelfService`.
