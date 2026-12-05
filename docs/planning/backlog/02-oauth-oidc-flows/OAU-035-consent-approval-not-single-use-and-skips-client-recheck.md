# OAU-035: Consent approval is not single-use under concurrency and does not re-check the client

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (traced in code; the race needs two parallel requests) |
| Mode | Both |
| Component | `internal/oauth/service_authorize.go` (`HandleConsent`), `internal/oauth/repository_consent_challenge.go` |
| Standard | RFC 6749 §10.5 (codes single-use), RFC 9700 §2.1 |
| Found | Re-audit 2026-11-28 |

## Summary
`POST /oauth/consent` reads the consent challenge outside the transaction, then inside the transaction creates an authorization code and deletes the challenge. The delete does not check that it removed a row, so two parallel approvals of the same challenge both mint a code. The approval path also never re-loads the client, so a client disabled during the 10-minute consent window still receives a code. `ContinueAuthorize` already does both things correctly (claim-by-consume, client status re-check).

## Evidence
- `internal/oauth/service_authorize.go:641` — `FindChallengeByUUID` outside the tx.
- `:691-737` — tx: upsert grant, create code, `DeleteChallengeByUUID`.
- `internal/oauth/repository_consent_challenge.go:58-61` — delete with no `RowsAffected` check.
- `:631-738` — no client lookup or status check; challenge TTL is 10 min (`:31`).
- Contrast `ContinueAuthorize`: `Consume` + `ErrAlreadyConsumed` (`:1171,1188`) and status re-check (`:1144-1150`).

## Impact / failure scenario
- A double-submitted or scripted parallel approval yields two valid codes for the same user/client/redirect. Each code is still single-use and PKCE-bound, so the effect is duplicate grants/sessions, not a takeover.
- An operator disables a client; a user who already sits on its consent screen can still approve and get a code (the token endpoint then refuses an inactive client, so the code is unusable — the gap is consistency, not exposure).

## Root cause
Consent approval was written before the claim-by-consume pattern used in `ContinueAuthorize` and the broker callback.

## Recommended fix
- Make the delete the claim: inside the tx, delete with `RowsAffected == 1` or return `invalid_request` ("consent challenge already used").
- Load the client in `HandleConsent` and refuse with `invalid_request` when it is not active (same check as `ContinueAuthorize`).
- Keeps: the approve/deny UX, the deny redirect with `access_denied` + `state`, the grant upsert, and the audit events.

## Acceptance criteria
- [ ] Two concurrent approvals of one challenge → exactly one code, the other gets `invalid_request`.
- [ ] Approving a challenge whose client was deactivated → `invalid_request`, no code row.
- [ ] Single normal approval unchanged.

## Tests to add
- Service test with a repo double whose delete reports 0 rows → error, no code.
- Service test with inactive client → error.

## Related
OAU-001 (who may call the consent endpoint), TST-012 (single-use on real DB).

## Fix 2026-11-28
- `DeleteChallengeByUUID` is the claim (`ErrAlreadyConsumed` when no row went) and runs first in the approval transaction, so two parallel approvals mint one code; the loser gets `invalid_request`.
- Approval re-loads the client and refuses an inactive one, as `ContinueAuthorize` does.
- Tests: `TestConsentChallengeRepository_DeleteIsAClaim`, `TestHandleConsent_ClaimsTheChallengeAndRechecksTheClient/*` (failed before the fix). HandleConsent tests now provide an active client (`consentClientRepo`).
