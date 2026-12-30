# Operator Runbook

> **Before deploying behind a reverse proxy / ingress, read
> [Production Edge & Security Hardening](edge-and-security-hardening.md).** It
> covers the two edge settings an auth service must get right — proxy header
> buffers (or login 502s on the `Set-Cookie` JWTs) and trusted forwarded headers
> — plus non-root secret/cert readability. Each is easy to miss and each breaks
> production on its own. [Reference production topology](reference-topology.md)
> shows which host goes to which port and what must never be public.

## Deployment

The all-in-one image serves four HTTP ports — `:8080` control API, `:8081` public
data API (OAuth2/OIDC), `:3000` console SPA, `:3001` identity SPA — plus `:8082`
metrics and `:50051` gRPC. It serves plain HTTP; terminate TLS at the edge, and
expose only the **public** ports to the internet while keeping
the **private** ports internal/VPN-only.

### Docker

Run the released image from [Docker Hub](https://hub.docker.com/r/xreyc/maintainerd-auth),
pinned to a version. The private ports are bound to the host's loopback here; publish them only
on an internal network.

```bash
docker run -d \
  --name auth \
  -p 8081:8081 -p 3001:3001 \
  -p 127.0.0.1:8080:8080 -p 127.0.0.1:3000:3000 -p 127.0.0.1:8082:8082 \
  --env-file .env \
  xreyc/maintainerd-auth:0.2.2
```

To try it on your own machine, use the [quick start](../../examples/quickstart/README.md) instead.

The image runs as non-root (uid 65532); any bind-mounted secret/cert must be
readable by that uid — prefer `--env-file` / a secret manager over bind mounts.

### Docker Compose

```yaml
services:
  auth:
    image: xreyc/maintainerd-auth:0.2.2
    ports:
      - "8081:8081"
      - "3001:3001"
      - "127.0.0.1:8080:8080"
      - "127.0.0.1:3000:3000"
      - "127.0.0.1:8082:8082"
    env_file: .env
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_healthy
  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: maintainerd
      POSTGRES_PASSWORD: changeme
      POSTGRES_DB: maintainerd
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U maintainerd"]
      interval: 5s
  redis:
    image: redis:7-alpine
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
volumes:
  pgdata:
```

This PostgreSQL has no TLS, and `APP_ENV=production` refuses to start without it. Point `DB_*` at a
database with TLS in production.

### Kubernetes

Key considerations:
- Use Secrets for `JWT_PRIVATE_KEY`, `JWT_PUBLIC_KEY`, `APP_ENCRYPTION_KEY`, `HMAC_SECRET_KEY`
- Set `SECRET_PROVIDER=env` for env-var-based secrets (or use external secret manager)
- Enable `DB_SSLMODE=verify-full` and `REDIS_TLS=true` (or a `rediss://` `REDIS_ADDR`) in production; `require` encrypts without verifying the server certificate
- Use readiness probes: `GET /readyz` (checks DB + Redis + JWKS)
- Use liveness probes: `GET /livez` (process-level only)
- Set resource limits: recommend 256Mi memory, 0.5 CPU minimum
- **Run non-root with a hardened `securityContext`** (`runAsNonRoot: true`,
  `runAsUser`/`runAsGroup`/`fsGroup: 65532`, `readOnlyRootFilesystem: true` with a
  writable `/tmp` emptyDir, drop `ALL` capabilities, `seccompProfile:
  RuntimeDefault`). The image is already uid 65532.
- **Mounted Secret/ConfigMap volumes need `defaultMode: 0440`** so the non-root
  uid can read them — `fsGroup` alone does not (they are read-only projected
  volumes). Applies to any mounted gRPC/TLS certs or key files.
- **Ingress must set `nginx.ingress.kubernetes.io/proxy-buffer-size: "16k"`** (or
  raise your edge's response-header buffer) — login/refresh set the JWTs as
  `Set-Cookie` headers that overflow the default buffer and 502 otherwise.
- **Trust forwarded headers from the edge only** — set `TRUSTED_PROXY_CIDRS` to
  the ingress/LB range; never `TRUST_ALL_PROXIES=true` in production.

See **[Production Edge & Security Hardening](edge-and-security-hardening.md)** for
the full securityContext, Secret `defaultMode`, ingress annotations, and a sample
hardened edge config.

## Key Rotation

`JWT_PRIVATE_KEY` is the boot key; every key lives in the `signing_keys` table, which all replicas share. A key's `created_at` is when it starts signing: the newest active row whose `created_at` has passed signs, and every active row is published in JWKS and verifies.

### Scheduled rotation

Set `SIGNING_KEY_ROTATION_DAYS` (off by default; 90 is a reasonable value) and the server rotates on its own, with no downtime and no operator (PLT-039):

1. Once the signer has signed for the period, the replica holding the rotation lock stores the next key with a `created_at` **1 h 1 min ahead**. JWKS publishes it at once, so relying parties that cache JWKS for an hour (`Cache-Control: max-age=3600`) hold it before the first token it signs.
2. When that time passes, each replica's key sync (every minute) makes it the signer. The previous key keeps verifying and stays in JWKS.
3. A superseded key stays published for **7 days and 1 minute** after it stopped signing (longer than any access or ID token lives, plus clock skew). The next rotation retires it after that.

Each step is written to the audit log as `signing_key.scheduled_rotate`, with no actor. The worker checks every 10 minutes.

### Manual rotation

Rotate, retire or disown a key through the internal signing-keys API (permission `security:rotate-keys`), whether or not scheduled rotation is on:

```bash
POST /api/v1/oauth/signing-keys/rotate             # new key signs at once; the old one keeps verifying
POST /api/v1/oauth/signing-keys/{kid}/retire       # stop publishing an old key whose tokens have expired
POST /api/v1/oauth/signing-keys/{kid}/compromise   # emergency: unpublish + stop verifying; rotates if it was signing
GET  /api/v1/oauth/signing-keys                    # what is active; a created_at in the future is a key published ahead
```

The replica that handles the call applies it at once; the others reload the key set within a minute (and immediately when they see a token signed by a key they do not hold yet). `/.well-known/jwks.json` is read from the table, so it changes at once on every replica, but relying parties may cache it for up to an hour. A manual rotation therefore signs before every relying party has the new key; prefer scheduled rotation, or rotate in a quiet window.

`retire` is refused (409) for the signer, for the last active key, and for a key that stopped signing less than 7 days and 1 minute ago, since tokens it signed may still be valid; the answer says when it can be retired. To remove a key at once, mark it compromised, accepting that its live tokens break. To replace the env key itself, set a new `JWT_PRIVATE_KEY`/`JWT_PUBLIC_KEY` **with a new `JWT_KEY_ID`** and redeploy: the new key becomes the newest row and signs; retire the old one once its tokens have expired.

## Scaling

The service is stateless — all state is in Postgres and Redis. Horizontal scaling:

```bash
kubectl scale deployment auth --replicas=3
```

With Docker Compose, `docker compose up -d --scale auth=3` works only when the service
publishes no fixed host ports: put a load balancer on the same network in front of it. The
quickstart publishes fixed ports, so it runs one replica.

### Connection pooling with PgBouncer

For production deployments with multiple app instances, front Postgres with
PgBouncer in transaction mode to reduce connection overhead.

PgBouncer requirements:
- Startup migrations hold a **session-level** advisory lock on one pinned
  connection for the whole run. Transaction pooling does not keep a session, so
  point the instances at Postgres directly (or a session-mode pool) while they
  migrate, or run one instance against Postgres directly for the release.
- The DSN sends `options='-c statement_timeout=…'`. Add
  `ignore_startup_parameters = options` to PgBouncer and set
  `statement_timeout` on the database role instead.

Size per-instance `DB_MAX_OPEN_CONNS` as:

```
DB_MAX_OPEN_CONNS = (max_connections − reserved) / instance_count
```

- `max_connections`: your Postgres server's `max_connections` setting
- `reserved`: connections for maintenance, monitoring, and admin (typically 5–10)
- `instance_count`: number of auth service replicas

Example for 3 replicas with Postgres `max_connections = 100` and `reserved = 10`:

```
DB_MAX_OPEN_CONNS = (100 − 10) / 3 = 30
```

### Token endpoint budgets

`/oauth/token` and `/oauth/introspect` each allow one client 600 successful
responses a minute, and one IP 10 failed ones; past that they answer 429 with
`Retry-After`. A backend that exchanges codes for all of its users can need more:
raise `OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE`. The limit covers every client of the
instance; there is no per-client setting. Raise `OAUTH_TOKEN_FAIL_RATE_PER_MINUTE`
only for many users behind one IP, because it slows secret guessing.

### Sign-in budgets per address

The public API counts per IP address, and a company or a school is one address.
Successful sign-ins are not limited. Failed ones are, at 20 a minute, and so are
sign-ups and requests that send a message, at 10 a minute. When many people start
at the same time from one place, raise `AUTH_RATE_PER_MINUTE` for sign-ups and
`PUBLIC_RATE_PER_MINUTE` (600) for everything together. Behind a proxy, set
`TRUSTED_PROXY_CIDRS` first: without it everybody has the proxy's address.

### Session stickiness

Cookie-based sessions (`__Host-access_token`) don't require stickiness — the JWT is self-contained. If using reference tokens, all instances share the same Redis denylist.

## Recovery

### Database failure

Restore Postgres, together with the matching encryption keys, as described in [Backup and restore](backup-and-restore.md#restore-runbook), then restart auth; it re-establishes its connections on its own.

### Redis failure

Redis is a cache and a coordination store. Postgres holds every security
decision that must survive Redis. While Redis is down or after it restarts
empty:

| Check | Behaviour without Redis |
|---|---|
| Access-token validation (PDP, gRPC, userinfo, introspection, management API) | **Keeps working.** A revoked token is still refused: logout, RFC 7009 `/revoke` and a replayed authorization code record the revocation in Postgres (`oauth_token_revocations`), and the check asks Postgres whenever Redis misses or errors. The `jti_denylist_fallbacks_total` counter and a warning, at most once a minute, show that the fallback is active. If Postgres fails too, validation fails closed. |
| Logout and `/revoke` | Succeed when Postgres records the revocation; fail when it cannot. |
| Login lockout (failed-attempt counter) | **Fails closed:** logins are refused with "temporarily unavailable" until Redis answers. |
| DPoP proof replay and `private_key_jwt` assertion replay | **Fail closed:** the proof or assertion is refused. |
| REST and OAuth token-endpoint rate limits (abuse throttles) | **Fail open:** requests pass unthrottled. |

1. Restart Redis.
2. Auth reconnects on the next request. Nothing needs replaying: rate-limit
   counters start cold, and the access-token denylist refills from new
   revocations while Postgres keeps answering for the old ones.

### Lost JWT keys

`JWT_PRIVATE_KEY` is only the first key. Keys created by a rotation are in Postgres,
encrypted with `APP_ENCRYPTION_KEY`, and come back with the database. If the key in the
environment is lost:
1. Generate a new pair: `openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out jwt.key` and `openssl pkey -in jwt.key -pubout -out jwt.pub`
2. Set `JWT_PRIVATE_KEY` and `JWT_PUBLIC_KEY`, and give `JWT_KEY_ID` a **new** value (startup refuses a known id with another key)
3. Restart the service. The new key signs from then on
4. Tokens signed by the old key keep working until they expire, because its public half is still in `signing_keys`. If the key may have leaked, mark it compromised in the console (Security → Signing keys)

### Replacing the encryption key

`APP_ENCRYPTION_KEY` seals the secrets in the database. To replace it without losing any:

1. Set `APP_ENCRYPTION_KEYS_PREVIOUS` to the old key and `APP_ENCRYPTION_KEY` to the new one, and restart every replica. Old rows are read with the old key, new ones are written with the new key.
2. Run `auth reencrypt` once with the same environment, for example `docker exec <container> auth reencrypt`. It seals every stored secret and signing key again under the new key while the server keeps running. It can be run again at any time, and skips what is done.
3. When it ends with `failed: 0`, remove `APP_ENCRYPTION_KEYS_PREVIOUS` and restart. If it reports values that no key opens, it exits with an error and names each row: keep the old key and add the one that is missing.

Backups from before step 2 still need the old key, so keep it with them.

If the old key leaked, also renew the secrets themselves (client, provider and webhook secrets, the email and SMS passwords, authenticator apps, and the signing key): whoever had the key and a copy of the database could read them.

### Lost encryption key

If `APP_ENCRYPTION_KEY` is lost:
1. Encrypted data at rest (authenticator-app secrets, client, provider and webhook secrets, email and SMS passwords, rotated signing keys) is **unrecoverable**
2. Generate a new key and restart
3. Users will need to re-enroll MFA and providers will need reconfiguration

### An owner lost the second factor

The owner signs in with one of the ten backup codes and sets up a new factor. Without a
code, nobody inside the tenant can help: administrators cannot reset the owner's second
factor, or they could weaken the account above theirs.

- **Any tenant but the root one:** a platform administrator opens the tenant in the root
  console and reassigns the ownership to another member, with a reason. The new owner
  resets the second factor on the Users page and transfers the ownership back.
- **The root tenant**, whose owner never changes: remove the factors in the database, then
  let the owner sign in with the password and set up a new one at once.

  ```sql
  BEGIN;
  UPDATE users SET is_totp_enabled = FALSE, is_webauthn_enabled = FALSE WHERE username = 'the-owner' AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system);
  DELETE FROM user_mfa_totp_secrets WHERE user_id = (SELECT user_id FROM users WHERE username = 'the-owner' AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system));
  DELETE FROM user_mfa_webauthn_credentials WHERE user_id = (SELECT user_id FROM users WHERE username = 'the-owner' AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system));
  DELETE FROM user_mfa_phones WHERE user_id = (SELECT user_id FROM users WHERE username = 'the-owner' AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system));
  DELETE FROM user_mfa_emails WHERE user_id = (SELECT user_id FROM users WHERE username = 'the-owner' AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system));
  COMMIT;
  ```

### Nobody can sign in any more

From v0.2.1 on, maintenance mode and a tenant's own request limit do not stop an administrator who may change
them, and an IP rule that would block its author is refused. If a tenant is locked out all the same, or runs an older
version, switch the setting off in the database. Replace `acme` with the tenant's name; the change works within a minute.

```sql
UPDATE tenant_settings SET maintenance_config = maintenance_config || '{"enabled": false}', rate_limit_config = rate_limit_config || '{"enabled": false}'
 WHERE tenant_id = (SELECT tenant_id FROM tenants WHERE name = 'acme');
UPDATE ip_restriction_rules SET status = 'inactive' WHERE tenant_id = (SELECT tenant_id FROM tenants WHERE name = 'acme');
```

### First-run setup

If the database is fresh:
1. `GET /setup/status` — check setup step (`setup_token_required` says whether the token is needed)
2. `POST /setup/create_tenant` — create initial tenant (one-time)
3. `POST /setup/create_admin` — create super-admin user
4. `POST /setup/complete` — lock setup

Setup is gated so the first visitor to a fresh public instance cannot become root admin.
Set `SETUP_BOOTSTRAP_TOKEN` (at least 32 random bytes, e.g. `openssl rand -hex 32`) and send
it in the `X-Setup-Token` header (the console wizard asks for it). Without a token, an
`APP_ENV=production` instance accepts setup only from a direct loopback peer, for example
`curl http://127.0.0.1:8080/api/v1/setup/...` on the host; a request relayed by a proxy is
refused with 403. Development (`APP_ENV=development`) stays open.

## Monitoring

### Metrics

Prometheus endpoint: `GET /metrics` on the dedicated management listener, port 8082 by default (`MANAGEMENT_PORT`).

Key metrics:
- `build_info` — version, commit, build date
- `http_server_request_duration_seconds` — request latency; its `_count` series is the request count by method, route and status
- `auth_events_total` — sign-ins, tokens, lockouts and other security events, by result
- `security_denials_total` — permission denials, rate limits and blocked IPs
- `audit_write_failures_total` — alert on any increase: the audit trail has a gap
- `jti_denylist_fallbacks_total` — Redis failed and Postgres answered revocation checks

### Health endpoints

| Endpoint | Purpose | Port |
|----------|---------|------|
| `/healthz` | Liveness — process running | 8080, 8081 |
| `/livez` | Liveness — process + version (8081: status only) | 8080, 8081, 8082 |
| `/readyz` | Readiness — DB + Redis + JWKS; per-dependency detail on 8080/8082 only, never rate-limited | 8080, 8081, 8082 |

### Logs

JSON structured logs via stdout. Key fields: `level`, `msg`, `trace_id`, `span_id`, `request_id`.

```bash
# Filter errors
docker logs auth 2>&1 | jq 'select(.level == "ERROR")'
```

## Backups

Postgres is the only state to back up, and it is restored together with `APP_ENCRYPTION_KEY`, `APP_ENCRYPTION_KEYS_PREVIOUS` and `HMAC_SECRET_KEY`. Use point-in-time recovery (target RPO 5 minutes) and keep a daily `pg_dump`. The procedure, the restore runbook and the nightly restore drill are in **[Backup and restore](backup-and-restore.md)**.

## Upgrading

Maintainerd Auth follows semantic versioning; images are published to Docker Hub as `:<version>` and `:latest` (releases only). Every push to `main` that passes CI also publishes `:edge` and `:sha-<short>` (`.github/workflows/edge.yml`): current main for development, never for production.

1. **Read the release notes** in [`CHANGELOG.md`](../../CHANGELOG.md) for the target version and note any `BREAKING` entries.
2. **Back up the database** (see Backups above) before any upgrade.
3. **Pull the new image** by its immutable version tag (never rely on `:latest` in production), e.g. `docker pull xreyc/maintainerd-auth:<version>`.
4. **Apply migrations.** By default (`MIGRATE_ON_BOOT=true`) they run when the server starts (ordered registry in `internal/platform/runner/migration.go`, guarded by a Postgres advisory lock and the `schema_migrations` table, so concurrent replicas are safe). For a rolling or ecosystem deployment, run **`auth migrate`** once as a pre-upgrade job with the deployment's environment (for example a Kubernetes Job or Helm `pre-upgrade` hook: `command: ["/usr/local/bin/auth", "migrate"]`), and run the replicas with `MIGRATE_ON_BOOT=false`: they then only check the schema and never queue on the lock, and the old release keeps serving on the expanded schema. `auth migrate` exits non-zero on any failure, which stops the rollout. Before applying anything, boot and `auth migrate` check every applied migration's checksum against the code (see [Migration checksums](#migration-checksums)). From v0.2.0, migrations are forward-only and expand/contract ([database migrations](../contributing/database-migrations.md#from-the-v020-tag-expandcontract)).
5. **Roll instances** one at a time behind the load balancer; readiness is gated by `/readyz`, and graceful shutdown drains in-flight requests, so rolling restarts drop no traffic.
6. **Verify** `/livez`, `/readyz`, and the reported version (`APP_VERSION` or the build-injected value) after the roll.
7. **Rollback:** redeploy the previous image tag. With `MIGRATE_ON_BOOT=false`, the previous binary starts on the newer schema and logs the migrations it does not know: from v0.2.0 they are additive (expand/contract). With `MIGRATE_ON_BOOT=true`, the previous binary refuses to start under the default `MIGRATIONS_VALIDATE=strict` ("recorded as applied but this build does not know it"): restore the pre-upgrade backup, or set `MIGRATE_ON_BOOT=false` for the rollback. The same applies to an old replica that restarts in the middle of a rolling upgrade.

### Upgrading from v0.1.0 to v0.2.0

**v0.2.0 requires a fresh database.** Before v0.2.0, migrations were edited in place (the pre-release create-only policy), and a database only records which migration versions ran, not what they contained. A database created by v0.1.0 therefore has an older schema that no upgrade can reconcile. v0.2.0 detects it — its `schema_migrations` rows have no checksum — and refuses to start with "v0.2.0 requires a fresh database".

1. Export anything you need to keep through the API (tenants, clients, users) or plan to recreate it; there is no in-place data migration.
2. Back up the v0.1.0 database, then point v0.2.0 at a new, empty database (or drop and recreate the old one).
3. Start v0.2.0: it applies every migration and records their checksums, then run [first-run setup](#first-run-setup).

Do not set `MIGRATIONS_VALIDATE=warn` to get past this check: the schema really is different, and the server would fail or misbehave on the first query that touches an edited table.

### Migration checksums

`schema_migrations` stores, for each applied migration, a SHA-256 checksum of the SQL it executed. On every boot, under the migration advisory lock and before anything is applied, the server compares the table with the migrations built into the binary and, with `MIGRATIONS_VALIDATE=strict` (the default), refuses to start when:

| Log message | Meaning | Fix |
|---|---|---|
| `migration NNN_… was applied with different SQL` | That migration's SQL was edited after this database applied it. | Development: reset the database. Released versions: this is a bug in the release — migrations are frozen from v0.2.0 and a change must ship as a new forward migration. Report it, and run the release that created the database meanwhile. |
| `… applied migration(s) have no checksum` | The database was created by v0.1.0 (or a build of main before checksums). | See [Upgrading from v0.1.0 to v0.2.0](#upgrading-from-v010-to-v020). |
| `migration NNN_… is recorded as applied but this build does not know it` | A newer (or different) build migrated this database. | Run that build, or restore a backup taken before it ran. See Rollback above. |

`MIGRATIONS_VALIDATE=warn` logs each of these at error level and starts anyway. It is dangerous — the code may not match the schema — and exists only to get a deployment up long enough to investigate.
