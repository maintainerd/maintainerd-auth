# TOK-021: A rotation can unpublish the key that was signing until a second ago, so external verifiers reject still-valid tokens

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code). To confirm at runtime: with two DB keys, set the current active key's `created_at` to 8 days ago, mint a token, call `POST /api/v1/oauth/signing-keys/rotate`, then `GET /.well-known/jwks.json`. Expect the token's `kid` to be missing. |
| Mode | Both |
| Component | `internal/oauth/startup_signing_key.go` (`rotateGlobalSigningKey`), `internal/oauth/repository_signing_key.go` (`FindActiveByTenantID`), `internal/oauth/handler_discovery.go` (`JWKS`) |
| Standard | RFC 7517 §5 / OIDC Core §10.1.1 (keep publishing a key while tokens signed with it can still be presented) |
| Found | Re-audit 2026-11-28 |

## Summary
After a rotation, `rotateGlobalSigningKey` retires every previous key whose **creation date** is older than the 7-day retention window. The retention window is meant to start when a key **stops signing**, not when it was created. A key that has been the active signer for more than 7 days is therefore retired in the same call that replaces it, and JWKS (which lists only `status = active` DB rows) stops publishing it at once. Rotation is manual today (`POST /oauth/signing-keys/rotate`), and operators usually rotate weekly or less often, so this is the normal case, not an edge case.

## Evidence
1. `internal/oauth/startup_signing_key.go:98-107`:
   ```go
   cutoff := time.Now().Add(-signingKeyRetentionWindow)
   for _, old := range previous {
       if old.KID == kid || old.CreatedAt.After(cutoff) {
           continue
       }
       if err := repo.RetireByKID(old.KID); err != nil {
   ```
   `signingKeyRetentionWindow = jwtplatform.RefreshTokenTTL` (7 days, `:57-60`). `previous` is every active row, including the key that was signing until this call (`:63`).
2. JWKS lists only active rows: `internal/oauth/repository_signing_key.go:20-27` (`status = 'active'`), used by `ListJWKS` (`internal/oauth/service_signing_key.go:181-198`) and the JWKS handler (`internal/oauth/handler_discovery.go:144-158`).
3. The comment at `startup_signing_key.go:57-59` states the intent: keep a superseded key published for the longest token lifetime. The model has no "superseded at" value to measure that from: `RotatedAt` exists (`internal/oauth/model_signing_key.go:21`) but is written only when a key is retired (`repository_signing_key.go:42-46`), so it means "retired at".

## Impact / failure scenario
An operator rotates monthly. Right after the rotation, every outstanding access token (15 min) and ID token (1 h) carries the old `kid`, which is no longer in JWKS. External resource servers and RPs (the JWKS path, which is the one that currently works for external apps) reject them until they expire. Combined with TOK-003, maintainerd itself rejects them too.

## Root cause
Retention is measured from key creation instead of from when the key was superseded.

## Recommended fix
Record when a key is superseded (a new column added in the signing-keys migration in place; `rotated_at` already means "retired at" and the key list shows it) and retire only keys superseded longer ago than the retention window. Keep: the 7-day retention rule, the "never retire the last active key" guard (`service_signing_key.go:157-175`), persist-before-install ordering, and the JWKS union of DB and memory keys.

## Acceptance criteria
- [ ] A key stays in JWKS for the full retention window after it stops signing, regardless of its age.
- [ ] Keys superseded longer ago than the window are retired on the next rotation.

## Tests to add
- Unit test on `rotateGlobalSigningKey` with a fake repo: active key created 30 days ago is NOT retired by the rotation that supersedes it; a key superseded 8 days ago IS retired.
- Handler test: JWKS after rotation contains both the new and the just-superseded `kid`.

## Related
TOK-003 (in-memory verifier loses the old key), TOK-004 (compromised key handling).

## Fix 2026-11-28
Retention is measured from when a key stopped signing. The newest key signs, so a key stops signing when the next newer key is created: `rotateGlobalSigningKey` walks the previous active rows newest-first and retires a key only when its successor's `created_at` (now, for the key that was signing) is older than the 7-day window. No new column was needed (the ticket proposed `superseded_at`), so no migration change. If a successor was later retired or compromised, the next active successor is used, which only keeps a key longer. Preserved: 7-day rule, last-key guard, persist-before-install. JWKS no longer unions memory keys (TOK-004), but every signer has a row, so the signing key is always published.
- Tests: `TestRotateGlobalSigningKey/retention_runs_from_when_a_key_stopped_signing_(TOK-021)` (30-day-old signer kept, 40-day-old key retired, JWKS keeps the former), `.../a_key_superseded_inside_the_window_is_not_retired`. Failed with retention from creation (mutation run).
