# OAU-036: Code replay still revokes every refresh token of the user+client, contradicting the per-code revocation next to it

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Likely — the code is traced; open question: is `RevokeByUserAndClient` at `service_token.go:190` meant to stay? |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeAuthorizationCode` reuse branch) |
| Standard | RFC 6749 §4.1.2 (revoke tokens issued from the replayed code), RFC 9700 §4.5 |
| Found | Re-audit 2026-11-28 |

## Summary
When a used authorization code is presented again, the code's own comment says revoking all refresh tokens of the user+client pair "does both too much and too little" (a sign-out-everywhere DoS lever) and that the tokens issued from this code should be revoked instead. The next two lines do both: `revokeTokensIssuedFromCode` and then `RevokeByUserAndClient`. Either the comment or the call is stale.

## Evidence
`internal/oauth/service_token.go:182-190`:
```go
// RFC 6749 §4.1.2 says to revoke the tokens issued FROM THIS CODE. Revoking
// every refresh token for the user-client pair does both too much and too
// little: it destroys unrelated sessions on that client (a DoS lever — ...
s.revokeTokensIssuedFromCode(ctx, codeHash, authCode)
_, _ = s.refreshTokenRepo.RevokeByUserAndClient(authCode.UserID, authCode.ClientID)
```
`revokeTokensIssuedFromCode` (`internal/oauth/service_token_code_index.go`) denies the access token minted from the code. TST-002 notes the `RevokeByUserAndClient` call is never asserted by any test.

## Impact / failure scenario
Anyone who obtains a spent code (Referer/log leak) can replay it to sign the victim out of that client on every device. The refresh family minted from the code is revoked only as a side effect of the broad call, so removing the broad call alone would leave that family alive.

## Root cause
Per-code revocation was added for the access token, but the refresh-token side still uses the pair-wide revoke; the refresh family created by the code is not recorded against the code.

## Recommended fix
Confirm intent with the owner first. If per-code revocation is the intent: record the refresh `FamilyID` alongside the access-token JTI in the code index and revoke only that family on replay; then drop `RevokeByUserAndClient` here. Keeps: the critical `TokenReuse` audit event, the access-token JTI denial, and `invalid_grant` to the caller.

## Acceptance criteria
- [ ] Replaying a code revokes the access token and the refresh family minted from it.
- [ ] Other refresh families of the same user+client stay valid.

## Tests to add
- Service test: two families for one user+client, replay the code of the first → only the first family revoked.

## Related
TST-002 (replay guards untested), OAU-020 (also uses `RevokeByUserAndClient`).

## Fix 2026-11-28
- Intent taken from the code's own comment (per-code revocation). The code index record now carries the refresh family the first redemption minted (`OAuthTokenResult.RefreshFamilyID`); a replay revokes that family plus the access token. `RevokeByUserAndClient` on replay is gone.
- The record lives as long as the issued access token; a replay after that revokes nothing (the code itself is already used).
- Test: `TestCodeReplay_RevokesOnlyTheFamilyTheCodeMinted` (failed with the old broad revocation restored).
