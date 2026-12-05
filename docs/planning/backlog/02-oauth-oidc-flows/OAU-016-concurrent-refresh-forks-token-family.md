# OAU-016: Concurrent refresh requests with the same refresh token both succeed and fork the token family, defeating reuse detection

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code; race window requires concurrency) |
| Mode | Both |
| Component | `internal/oauth/service_token.go` (`exchangeRefreshToken`, in-flight file), `internal/oauth/repository_refresh_token.go` (`RevokeByID`) |
| Standard | RFC 9700 §4.14.2 (refresh token rotation & replay detection), RFC 6749 §10.4 |

## Summary
The refresh grant reads the stored token outside the transaction, checks `IsRevoked == false`, then inside the transaction calls `RevokeByID`, whose `UPDATE … WHERE is_revoked = false` result is never checked for rows affected. Two concurrent requests presenting the same refresh token both pass the read check; under PostgreSQL READ COMMITTED the second UPDATE affects 0 rows and returns no error, so both requests mint a new refresh token in the same family. The authorization-code path guards exactly this with `MarkUsed` returning a conflict when 0 rows are affected; the refresh path does not.

## Evidence
`internal/oauth/service_token.go:376-390` (read, outside tx) and `:466-475` (inside tx):
```go
storedToken, err := s.refreshTokenRepo.FindByTokenHash(tokenHash)
...
if storedToken.IsRevoked { ... }
...
if rotate {
    if err := txRefreshRepo.RevokeByID(storedToken.OAuthRefreshTokenID); err != nil {
        return err
    }
}
```
`internal/oauth/repository_refresh_token.go:74-83` — `RevokeByID` returns only `.Error`; contrast `repository_auth_code.go:60-75` (`MarkUsed` → `NewConflict` on 0 rows).

## Impact / failure scenario
- Attacker with a stolen refresh token races the legitimate client's refresh (or simply redeems at the same moment): both receive valid, distinct refresh tokens in one family; neither later use looks like reuse, so the theft is never detected and the attacker keeps a live token.
- Benign: SPA with several tabs refreshing simultaneously silently multiplies live refresh tokens (counts against per-client limits).

## Root cause
Missing compare-and-swap on the rotation step.

## Recommended fix
Make `RevokeByID` (or a new `ConsumeForRotation`) return `ErrAlreadyConsumed` when `RowsAffected == 0`, and in `exchangeRefreshToken` treat that as reuse: inside the grace interval return `invalid_grant` without revoking; outside it revoke the family. Alternatively `SELECT … FOR UPDATE` the row inside the transaction and re-check `is_revoked`.

## Acceptance criteria
- [ ] Two concurrent refreshes with the same token yield exactly one success; the other gets `invalid_grant`.
- [ ] The family never contains two non-revoked tokens created from the same parent.

## Tests to add
- Repository test: `RevokeByID` on an already-revoked row returns a sentinel error.
- Service test with a repo mock returning 0 rows → `invalid_grant`, no new token created.

## Related
OAU-026 (refresh lifetime), OAU-011 (refresh audience).

## Fix 2026-11-28
- `RevokeByID` returns a `ConflictError` when 0 rows are affected (compare-and-swap, as `MarkUsed` for codes). The refresh grant maps it to `invalid_grant` and mints nothing; the loser's token is now revoked, so presenting it again is reuse.
- Tests: `TestRefreshTokenRepository_RevokeByID_AlreadyRevokedIsConflict`, `TestExchangeRefreshToken_LostRotationRaceIsInvalidGrant`. Both failed before the fix.
