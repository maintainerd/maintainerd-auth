# PLT-038: Backup and restore are three lines of runbook text: no point-in-time recovery guidance, no tooling and no tested restore drill

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Best practice |
| Severity | Medium |
| Confidence | Confirmed (docs read) |
| Mode | Both |
| Component | `docs/operations/operator-runbook.md`, `docs/operations/soc-compliance.md` |
| Standard | SOC 2 A1.2/A1.3 (backup and recovery testing); ADR-0006 §3 |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
The platform's IAM holds every tenant, user, key and policy. The runbook says "daily `pg_dump`, RPO 24h, RTO 1h" and "restore from backup, restart". There is no point-in-time recovery guidance, no statement of what must be restored together (Postgres plus the encryption key that wraps the signing keys), and no restore drill. The compliance tracker lists the drill as open.

## Evidence
- `docs/operations/operator-runbook.md:228-234` (backups), `:157-162` (database recovery).
- `docs/operations/soc-compliance.md:133-137` (DR/restore test open).
- Rotated signing keys are stored encrypted with `APP_ENCRYPTION_KEY` (`internal/oauth/startup_signing_key.go:232`), so a database restore without the matching key loses every rotated key.

## Impact / failure scenario
A 24 h RPO loses a day of sign-ups, grants and revocations. A restore without the encryption key invalidates every token signed with a rotated key.

## Root cause
Operations docs were written for a single standalone deployment.

## Recommended fix
- `docs/operations/backup-and-restore.md`: WAL archiving or managed PITR (target RPO 5 min); that Postgres plus `APP_ENCRYPTION_KEY`, `APP_ENCRYPTION_KEYS_PREVIOUS` and `HMAC_SECRET_KEY` are one restore unit; Redis needs no backup once PLT-034 is done.
- A scripted restore drill (`scripts/restore-drill.sh`: restore into a scratch database, boot, `/readyz`, verify JWKS and one login) run in CI weekly or before each release.

## Acceptance criteria
- [ ] The doc exists and names the restore unit.
- [ ] A drill has been run and its result recorded in `soc-compliance.md`.

## Tests to add
- The drill script itself, in CI.

## Related
PLT-017, PLT-034. ADR-0006 §3.
