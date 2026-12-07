# PLT-038: Backup and restore are three lines of runbook text: no point-in-time recovery guidance, no tooling and no tested restore drill

| Field | Value |
|---|---|
| Status | ✅ Done |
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

## Fix 2026-12-07
- `docs/operations/backup-and-restore.md`: the restore unit (Postgres plus `APP_ENCRYPTION_KEY`, `APP_ENCRYPTION_KEYS_PREVIOUS`, `HMAC_SECRET_KEY` and the env JWT key), why Redis needs no backup (and the logout-denylist caveat until PLT-034), RPO 5 min / RTO 1 h, PITR (managed providers, or pgBackRest/WAL-G with `archive_timeout = 60`) plus an encrypted daily `pg_dump`, an eight-step restore runbook (stop writes, restore into a new database, restore the keys of that time, `auth migrate`, one replica with `MIGRATE_ON_BOOT=false`, checks, serve, what the restore point lost, including revocations), and the drill. The runbook's Backups and Database failure sections point to it.
- Drill: `scripts/restore-drill.sh` with `scripts/restore_drill.py` (stdlib only). It boots auth on an empty database, runs setup, signs the admin in, enrols TOTP, steps up and rotates the signing key; `pg_dump`s the live database; restores it into a fresh one; runs `auth migrate`; boots auth with `MIGRATE_ON_BOOT=false` and an empty Redis; and passes only when the admin signs in (password + TOTP) with a token from the rotated key and every pre-dump token verifies (RS256, checked in Python) against the restored JWKS, and the server accepts the pre-dump step-up token.
- CI: `Restore drill` job in `.github/workflows/nightly.yml` (Postgres 17 and Redis 7 services; the client tools run from the `postgres:17-alpine` image).
- Run on 2026-12-07 locally (Postgres 16, Redis 7): passed. With a different `APP_ENCRYPTION_KEY` on the restored side it failed at the TOTP step, as intended. Recorded in `soc-compliance.md` (review record and the DR-test row).
- Not covered by the drill: a PITR restore, which depends on the provider; the doc asks for a yearly rehearsal.
