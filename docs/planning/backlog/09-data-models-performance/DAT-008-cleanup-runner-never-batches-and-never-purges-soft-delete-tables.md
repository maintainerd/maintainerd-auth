# DAT-008: The ephemeral-row cleanup never batches (GORM drops `LIMIT` on Postgres DELETE), and for soft-delete models it only sets `deleted_at` — `oauth_authorize_requests` grows by one row per `/authorize` forever

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Performance · Bug |
| Severity | High |
| Confidence | Confirmed (GORM DryRun with the pinned versions renders `DELETE FROM "oauth_authorization_codes" WHERE expires_at < …` with no LIMIT; postgres driver `DeleteClauses` = DELETE/FROM/WHERE/RETURNING) |
| Mode | Both |
| Component | `internal/oauth/cleanup_runner.go`; `DeleteExpired*` in `internal/oauth/repository_*`, `internal/user/repository_user_token.go`, `internal/notifier/repository_user_otp.go`, `internal/invite/repository_invite.go`, `internal/authn/repository_user_session.go`, `internal/user/repository_user_trusted_device.go` |

## Summary
Every 5 minutes the cleanup runner calls ten "batched" deletes written as `for { Where(...).Limit(10000).Delete(&X{}); if RowsAffected == 0 { break } }`. PostgreSQL has no `DELETE … LIMIT` and GORM's postgres dialect silently drops the clause. Each call therefore deletes *all* matching rows in one statement (one big lock, WAL burst and vacuum debt), then runs a second, empty pass. Three of the cleaned models declare `gorm.DeletedAt`, so their "delete" is an `UPDATE … SET deleted_at`. The rows are never removed, and every run re-scans an ever-growing range of already-deleted rows.

## Evidence
`internal/oauth/repository_auth_code.go:79-94` (the same shape exists at 10 sites):
```go
for {
    result := r.DB().
        Where("expires_at < ?", before).
        Limit(10000).
        Delete(&OAuthAuthorizationCode{})
    ...
    if result.RowsAffected == 0 { break }
```
`~/go/pkg/mod/gorm.io/driver/postgres@v1.6.2/postgres.go:81`: `DeleteClauses: []string{"DELETE", "FROM", "WHERE"}`.
Soft-delete models in the runner:
- `oauth/model_oauth_authorize_request.go:35` (`DeletedAt gorm.DeletedAt`); `repository_oauth_authorize_request.go:67-80`
- `invite/model_invite.go` (DeletedAt); `repository_invite.go:232-240`
- `user/model_user_trusted_device.go` (DeletedAt); `repository_user_trusted_device.go:57-62`

`069_create_oauth_authorize_requests_table.go:71`: `idx_oauth_authorize_requests_expires_at` is non-partial, so each run walks every soft-deleted row with `expires_at < now`.
Sessions: `authn/repository_user_session.go:113-117`:
```go
Where("expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)", time.Now(), time.Now().AddDate(0, 0, -30))
```
The only expiry index is `(expires_at) WHERE revoked_at IS NULL` (`047…:46-47`), so the OR branch forces a sequential scan of `user_sessions` every 5 minutes.
`cmd/server/workers.go:38`: the runner starts on every replica with no leader lock.

## Impact / failure scenario
At production volume (millions of authorize requests per month), `oauth_authorize_requests` and its indexes grow without bound, and the 5-minute cleanup gets slower each run until it overlaps itself. After an outage, the first run deletes a day of refresh tokens or codes in one transaction, causing replication lag and lock waits on the hottest write tables. N replicas multiply the work.

## Recommended fix
1. Batch with a key subquery: `DELETE FROM t WHERE <pk> IN (SELECT <pk> FROM t WHERE expires_at < $1 ORDER BY expires_at LIMIT 10000)`, and loop until fewer rows than the batch size are affected.
2. Use `Unscoped()` (hard delete) for ephemeral soft-delete models, or drop `deleted_at` from `oauth_authorize_requests` (expiry and status already express its lifecycle; edit migration 069 in place).
3. Split the session cleanup into two index-backed statements, and add `(revoked_at) WHERE revoked_at IS NOT NULL`.
4. Run the runner under a Postgres advisory lock (`pg_try_advisory_lock`) so only one replica works per tick, and pass a context.

## Checklist
| # | Item (file / table / query) | Status |
|---|---|---|
| 1 | `oauth_authorization_codes` — `repository_auth_code.go:79` | ⬜ Todo |
| 2 | `oauth_refresh_tokens` — `repository_refresh_token.go:153` | ⬜ Todo |
| 3 | `oauth_consent_challenges` — `repository_consent_challenge.go:66` | ⬜ Todo |
| 4 | `oauth_par_requests` — `repository_par_request.go:74` | ⬜ Todo |
| 5 | `oauth_device_codes` — `repository_device_code.go:127` | ⬜ Todo |
| 6 | `oauth_ciba_requests` — `repository_ciba_request.go:133` | ⬜ Todo |
| 7 | `oauth_authorize_requests` — `repository_oauth_authorize_request.go:67` (soft delete, never purged) | ⬜ Todo |
| 8 | `user_tokens` — `repository_user_token.go:96` | ⬜ Todo |
| 9 | `user_otps` — `repository_user_otp.go:85` | ⬜ Todo |
| 10 | `invites` — `repository_invite.go:232` (soft delete, never purged) | ⬜ Todo |
| 11 | `user_trusted_devices` — `repository_user_trusted_device.go:57` (soft delete, never purged) | ⬜ Todo |
| 12 | `user_sessions` OR predicate — `repository_user_session.go:113` | ⬜ Todo |
| 13 | Unbatched single-statement deletes: broker sessions, DPoP nonces, revocations, WebAuthn challenges | ⬜ Todo |
| 14 | Single-replica execution (advisory lock) for `StartCleanupRunner` | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Unit test asserting the rendered DELETE SQL contains a bounded subquery | unit | ⬜ Todo |
| 2 | Seed 25k expired rows → cleanup removes them in ≥3 statements and the table row count drops | integration | ⬜ Todo |
| 3 | `oauth_authorize_requests` row count returns to 0 after expiry plus cleanup | integration | ⬜ Todo |

## Related
DAT-010 (tables with no retention at all), DAT-014 (index bloat on the same tables), PLT-021 (workers not drained on shutdown).

## Fix 2026-11-28
Added `database.DeleteInBatches` (`internal/platform/database/delete_batches.go`): an Unscoped hard delete bounded by a primary-key subquery (`DELETE … WHERE pk IN (SELECT pk … LIMIT n)`), looping until a short batch. Used for items 8 (`user_tokens`), 10 (`invites`, now hard-deleted instead of soft-deleted forever) and 11 (`user_trusted_devices`).

Tests: `TestDeleteInBatches`, `TestInviteRepository_DeleteExpired_HardDeletesInBatches`, `TestUserTrustedDeviceRepository_DeleteExpired_HardDeletesInBatches`, and the tightened `TestUserTokenRepository_DeleteExpiredTokens`. The three repository tests failed before.

Left open (other fixers' packages): items 1-7 and 13 (`internal/oauth` repositories; each loop becomes a single `DeleteInBatches` call), 9 (`internal/notifier`), 12 (`internal/authn` sessions, plus a `(revoked_at) WHERE revoked_at IS NOT NULL` index in migration 047), 14 (advisory lock).

## Fix 2026-11-28 (second pass)
All remaining items done (commits `bf1a07cb`, `e9d590dc`, `f180fc35`):
- Items 1-7, 13: every OAuth cleanup (`auth_code`, `refresh_token`, `consent_challenge`, `par_request`, `device_code`, `ciba_request`, `oauth_authorize_request`, `broker_session`, `oauth_token_revocation`, `oauth_dpop_nonce`) and the WebAuthn challenge cleanup is a single `database.DeleteInBatches` call. These are hard deletes, so soft-delete tables (authorize requests, codes, PAR and others) are finally purged.
- Item 9: `user_otps` (`internal/notifier`) uses `DeleteInBatches`.
- Item 12: `user_sessions` cleanup is two batched deletes (`expires_at < now`; `revoked_at < now - 30d`) instead of one OR. Migration 047: `idx_user_sessions_expires_at` is no longer partial, and new `idx_user_sessions_revoked_at (revoked_at) WHERE revoked_at IS NOT NULL`.
- Item 14: new `database.RunExclusive(ctx, db, key, fn)` takes `pg_try_advisory_lock` on one pinned connection and unlocks on the same connection. Each cleanup tick runs inside it, so only one replica cleans per tick.
Tests (each failed on the old code, via `-overlay`): `TestOAuthCleanup_HardDeletesInBatches` (10 sub-tests), `TestUserOTPRepository_DeleteExpired_DeletesInBatches`, `TestUserSessionRepository_DeleteExpired_Batched`, `TestWebAuthnChallengeRepository_DeleteExpired_Batched`, `TestRunExclusive` (new helper). Six existing `repository_oauth_test.go` cases lost the second, zero-row DELETE expectation that the old loop issued.
Existing dev DB: recreate it, or `DROP INDEX idx_user_sessions_expires_at; CREATE INDEX idx_user_sessions_expires_at ON user_sessions (expires_at); CREATE INDEX idx_user_sessions_revoked_at ON user_sessions (revoked_at) WHERE revoked_at IS NOT NULL;`.
