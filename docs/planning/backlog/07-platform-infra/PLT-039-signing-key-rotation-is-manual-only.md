# PLT-039: Signing-key rotation is manual only: no schedule, no command, and the overlap period the runbook promises is not enforced in code

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Low |
| Confidence | Likely (rotation paths traced; the 7-day overlap in the runbook was not found in code) |
| Mode | Both |
| Component | `cmd/server/workers.go`, `internal/oauth/routes.go`, `internal/oauth/service_signing_key.go`, `docs/operations/operator-runbook.md` |
| Standard | NIST SP 800-57 Part 1 (cryptoperiods); ADR-0006 §3 (key rotation without downtime) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Rotation without downtime works when an operator calls `POST /oauth/signing-keys/rotate` on the console API with step-up: replicas pick the new key within a minute and JWKS keeps publishing old keys. Nothing rotates on a schedule, there is no CLI for an orchestrator, and retiring an old key is a separate manual call with no guard that every token it signed has expired.

## Evidence
- "Rotation itself is manual … nothing rotates on a timer" (`cmd/server/workers.go:89-92`).
- Rotate and retire are REST routes on `:8080` behind step-up (`internal/oauth/routes.go:297-302`).
- The runbook's overlap claim (`docs/operations/operator-runbook.md:98-111`) has no matching check in `service_signing_key.go`.

## Impact / failure scenario
Keys live until someone remembers to rotate. Retiring a key too early breaks every token it signed (up to the refresh-token lifetime for ID tokens kept by clients).

## Root cause
Rotation was built as an operator action.

## Recommended fix
- Add `SIGNING_KEY_ROTATION_DAYS` (default 0 = off). When set, the singleton worker (PLT-035 lock) rotates on schedule.
- Refuse `retire` while the key is younger than the longest access/ID token lifetime plus skew since it stopped signing, unless `force` with step-up.
- Fix the runbook to match.

## Acceptance criteria
- [ ] With rotation configured, a new key signs after the period and the old key stays in JWKS until retirement is allowed.
- [ ] An early `retire` is refused.

## Tests to add
- `internal/oauth/service_signing_key_test.go` for both rules.

## Related
PLT-017, PLT-035. ADR-0006 §3.

## Fix 2026-12-07
- `SIGNING_KEY_ROTATION_DAYS` (`config.SigningKeyRotationDays`, default `0` = off, as recommended; a negative or non-numeric value fails startup). Every replica runs `oauth.StartSigningKeyRotation` (`cmd/server/workers.go`), which returns at once when the period is 0 and otherwise calls `KeyRotationService.RotateIfDue` every 10 minutes. `RotateIfDue` takes its own advisory lock (`signingKeyRotationLockKey`, `database.RunExclusive`), so one replica acts, and audits each rotation as `signing_key.scheduled_rotate` (system action, no tenant).
- Publish before use: `rotateIfDue` stores the next key as an `active` row whose `created_at` is `signingKeyPublishLead` (1 h 1 min: the JWKS `max-age=3600` plus one sync interval) ahead. JWKS already publishes every active row, so the key is published at once; `syncSigningKeys` now makes the newest row whose `created_at` has passed the signer and loads a row dated ahead as verify-only, so every replica switches within a minute of that time. `GetActiveSigningKey` skips a row dated ahead. No new column, status or repository method, so the migration and the tenancy allow-list are unchanged.
- Keep the old key until its tokens expire: `retireSuperseded` (shared by manual and scheduled rotation) retires a key only `retireNotBefore` its stop, `RefreshTokenTTL` plus one minute of clock skew; `Retire` now refuses (409) a key that stopped signing more recently, and says from when it may be retired. Decision: no `force` flag; `compromise` (already step-up) is the path to remove a key at once.
- Tests (`internal/oauth/signing_key_schedule_test.go`): `TestRotateIfDue_OverlapWindows` (not due, published but not signing, no second publish while waiting, still not signing one minute before the lead, signing after it, the old key verifies and stays in JWKS, early retire refused, retired by the next rotation once expired), `TestRotateIfDue_ShortPeriodKeepsKeysForTheRetentionWindow`, `TestRotateIfDue_Errors`, `TestSyncSigningKeys_KeyPublishedAheadVerifiesOnly`, `TestKeyRotationService_RetireWaitsForTokensToExpire`, `TestKeyRotationService_RotateIfDue` (lock won, lock held elsewhere, lock error, failed step, no DB), `TestStartSigningKeyRotation`; `TestStartBackgroundWorkers_ScheduledKeyRotation` (cmd/server). Three existing tests retired a key the instant it was superseded; they now age it past the window first.
- Docs: runbook "Key Rotation" (scheduled and manual), `cryptography-and-keys.md`, env reference.
