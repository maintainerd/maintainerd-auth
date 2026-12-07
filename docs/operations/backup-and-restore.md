# Backup and Restore

maintainerd-auth holds every tenant, user, client, policy and signing key. In ecosystem mode the whole platform authenticates through it ([ADR-0006 §3](../adr/0006-standalone-and-ecosystem-modes.md)), so a lost database is a platform outage. This page is the backup procedure, the restore runbook and the drill that proves both work (PLT-038).

## What to back up: one restore unit

Postgres is the only state to back up. It is useless without the keys that seal parts of it, so the database and these settings are **one restore unit**: restore them together, from the same point in time.

| Item | Why it belongs to the unit |
|---|---|
| The Postgres database | Every tenant, user, client, grant, policy, audit row and signing key. |
| `APP_ENCRYPTION_KEY` | Seals TOTP secrets, WebAuthn credentials, provider settings and the private half of every **rotated** signing key. A database restored with another key loses all of them: MFA stops working and tokens signed with a rotated key stop verifying. |
| `APP_ENCRYPTION_KEYS_PREVIOUS` | Rows sealed under an earlier key that has not been re-encrypted yet. |
| `HMAC_SECRET_KEY` | Signs the URLs and SAML relay state the server issues. A different key only breaks links and SAML sign-ins in flight, but keep it with the unit so a restore changes nothing users can see. |
| `JWT_PRIVATE_KEY`, `JWT_PUBLIC_KEY`, `JWT_KEY_ID` | The boot key. Its row in `signing_keys` holds only the public half. |

Keep the secrets in a secret manager that versions them (see [secret management](../features/secret-management.md)), and record which version was live at each backup: a point-in-time restore needs the key versions of that time.

**Redis needs no backup.** It holds caches, rate-limit counters, replay caches and the logout denylist. A restore starts it empty. The authoritative revocation records (RFC 7009) are in Postgres. Until PLT-034 is done, a cold Redis forgets logout revocations of access tokens that have not expired yet (see the note at the end of the restore runbook).

## Targets

| | Target | How |
|---|---|---|
| RPO (data you can lose) | 5 minutes | Point-in-time recovery from continuous WAL archiving. The daily dump alone gives 24 hours. |
| RTO (time to serve again) | 1 hour | A restore into a new database, then the checks below. |

## Backup procedure

### 1. Point-in-time recovery (primary)

**Managed Postgres** (Amazon RDS or Aurora, Cloud SQL, Azure Database for PostgreSQL): turn on automated backups with point-in-time recovery, retention of at least 7 days (35 is better), and copies to a second region. Restore by creating a new instance at a timestamp.

**Self-managed Postgres:** archive WAL continuously and take a base backup every day, with [pgBackRest](https://pgbackrest.org/) or [WAL-G](https://github.com/wal-g/wal-g) writing to object storage in another region:

```ini
# postgresql.conf
wal_level = replica
archive_mode = on
archive_command = 'pgbackrest --stanza=auth archive-push %p'   # or: wal-g wal-push %p
archive_timeout = 60          # close a WAL segment at least every minute (RPO)
```

```bash
pgbackrest --stanza=auth --type=full backup     # daily, from cron or a Kubernetes CronJob
pgbackrest --stanza=auth check                  # alert when archiving stalls
```

Alert when WAL archiving fails or lags more than 5 minutes: from then on the RPO is the age of the last archived segment.

### 2. Daily logical dump (secondary)

A dump survives a corrupted base backup, can be restored into any newer Postgres major version, and is what the drill uses:

```bash
pg_dump --format=custom --no-owner --dbname="$DATABASE_URL" \
  | age -r "$BACKUP_RECIPIENT" > "auth-$(date -u +%Y%m%dT%H%MZ).dump.age"   # encrypt before it leaves the host
```

`pg_dump` takes a consistent snapshot while auth serves; no downtime is needed. Store dumps off-site with the same retention as the PITR window. The dump contains password hashes and sealed key material, so treat it as a secret.

## Restore runbook

1. **Stop writes.** Scale auth to zero, or take it out of the load balancer. Every replica writes (sessions, refresh tokens, audit), and a write to the damaged database is lost.
2. **Choose the restore point**: the newest moment before the damage (a bad migration, a destructive operation, corruption).
3. **Restore into a new database.** Never restore over the damaged one, which is the evidence of what went wrong.
   - PITR: create a new instance at the timestamp (managed), or `pgbackrest --stanza=auth --type=time --target="2026-12-07 10:42:00+00" restore` into an empty data directory.
   - Dump: `createdb auth_restored && pg_restore --no-owner --exit-on-error --dbname=auth_restored backup.dump`.
4. **Restore the keys of that time.** Set `APP_ENCRYPTION_KEY`, `APP_ENCRYPTION_KEYS_PREVIOUS` and `HMAC_SECRET_KEY` to the versions live at the restore point. If `APP_ENCRYPTION_KEY` was rotated after it, set the current key and put the restore point's key in `APP_ENCRYPTION_KEYS_PREVIOUS`.
5. **Apply migrations.** Point the deployment at the new database and run `auth migrate`. It applies whatever the running release has that the restore point did not, and refuses a database whose recorded migrations differ from the build (see [migration checksums](operator-runbook.md#migration-checksums)).
6. **Start one replica** with `MIGRATE_ON_BOOT=false` and check:
   - `GET /readyz` on `:8080` and `:8081` answers 200;
   - `GET /.well-known/jwks.json` lists the signing keys you expect;
   - an administrator can sign in, including the MFA step: that proves the encryption key matches.
7. **Serve again.** Scale out and put auth back behind the load balancer.
8. **After the restore**, tell relying parties and users what the restore point lost:
   - sign-ups, password changes, grants and policy changes after the restore point are gone;
   - refresh tokens and sessions issued after it fail, so those users sign in again;
   - a signing key rotated after it is gone, so tokens it signed stop verifying;
   - **revocations after the restore point are gone too.** If any was security relevant (a leaked token, a removed administrator), redo it, and if in doubt mark the signing key compromised so every token issued before the restore must be renewed.

## Restore drill

[`scripts/restore-drill.sh`](../../scripts/restore-drill.sh) proves the procedure end to end, and CI runs it every night (`Restore drill` in [`.github/workflows/nightly.yml`](../../.github/workflows/nightly.yml)):

1. boot auth on an empty database, run first-run setup, sign the administrator in, enrol TOTP, step up and rotate the signing key, so the database holds a sealed TOTP secret and a sealed private key;
2. `pg_dump` the database while auth serves;
3. restore the dump into a fresh database, run `auth migrate`, and boot auth on it with `MIGRATE_ON_BOOT=false` and an empty Redis;
4. pass only when the administrator signs in again (password and TOTP) with a token signed by the **rotated** key, and every token issued before the dump verifies against the restored JWKS, and the server still accepts the pre-dump step-up token.

Restoring with another `APP_ENCRYPTION_KEY` fails the drill at the TOTP step.

Run it by hand before a release, against any Postgres you may create databases on:

```bash
PGHOST=127.0.0.1 PGPORT=5432 PGUSER=postgres PGPASSWORD=… REDIS_URL=redis://127.0.0.1:6379 \
  ./scripts/restore-drill.sh
```

It creates and drops `restore_drill_source` and `restore_drill_target`, and generates throwaway keys. When the local `pg_dump` is older than the server, set `PG_WRAP="docker run --rm -i --network host -e PGHOST -e PGPORT -e PGUSER -e PGPASSWORD postgres:17-alpine"`. Record each manual drill in the [SOC 2 tracker](soc-compliance.md#review-record).

The drill does not cover a PITR restore, which depends on your provider or archive tooling: rehearse that at least once a year with the runbook above and record it the same way.
