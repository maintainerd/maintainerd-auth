# OAU-020: Revoking an app's consent grant leaves that app's refresh tokens working

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/oauth/service_consent.go` (`RevokeGrant`), `internal/oauth/repository_refresh_token.go` |
| Standard | RFC 7009 §2.1 (revoking a grant should invalidate tokens based on it), OIDC Core §11, GDPR Art. 7(3) withdrawal of consent |

## Summary
`DELETE /api/v1/oauth/consent/grants/{grant_uuid}` deletes the consent row only. The client's refresh tokens for that user (including `offline_access` families that rotate indefinitely) remain valid, so "remove app access" in the account console does not actually remove access. The repository already has `RevokeByUserAndClient` (used only on code replay).

## Evidence
`internal/oauth/service_consent.go:83-112`:
```go
if err := s.consentGrantRepo.DeleteByUserAndClient(userID, *found); err != nil {
    ...
}
```
No refresh-token, session or JTI revocation follows. `internal/oauth/repository_refresh_token.go:99-110` (`RevokeByUserAndClient`) has a single caller, `service_token.go:190` (code reuse).

## Impact / failure scenario
User revokes a suspicious third-party app's access in the account console → app keeps calling `/oauth/token grant_type=refresh_token` and receives new access tokens for weeks; only a password change or "sign out everywhere" stops it.

## Root cause
Consent was modelled as a UI-prompt cache, not as the grant that issued tokens.

## Recommended fix
In `RevokeGrant`, in one transaction: delete the consent row and `RevokeByUserAndClient(userID, clientID)`; optionally deny the JTIs of outstanding access tokens if tracked, and trigger back-channel logout to the client (OAU-021). Document that access tokens live until expiry.

## Acceptance criteria
- [ ] After revoking a grant, the client's refresh token for that user returns `invalid_grant`.
- [ ] Other clients' tokens for the same user are unaffected.

## Tests to add
- Service test: revoke grant → refresh repo `RevokeByUserAndClient` called with the right IDs; transactional rollback on failure.

## Related
OAU-021 (back-channel logout), OAU-001 (third-party tokens can call the grants API).

## Fix 2026-11-28
- `RevokeGrant` (`internal/oauth/service_consent.go`) now calls `refreshTokenRepo.RevokeByUserAndClient(userID, clientID)` before deleting the consent row, so the app's refresh tokens for that user (including `offline_access` families) stop working. Revoke-first order: if the delete then fails, the user retries and nothing usable was left. `NewOAuthConsentService` takes the refresh-token repository (wired in `internal/app/services.go`).
- Preserved: ownership check, 404 for someone else's grant, audit event. Other clients' tokens untouched (scoped by client). Access tokens still live until expiry.
- Test: `TestOAuthConsentService_RevokeGrant_RevokesClientRefreshTokens` — fails without the fix (overlay).
- Not done: back-channel logout to the client (OAU-021).
