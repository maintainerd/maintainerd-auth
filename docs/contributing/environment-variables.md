# Environment Variables

This is the **single source of truth** for every environment variable **maintainerd-auth**
reads. It is generated from the actual `config.Init()` and the `os.Getenv` / secret-provider
call sites in the code, so it stays in step with the binary.

> **Security notice** — never commit a `.env` with real credentials. `.env`, `.env.local`
> and the per-app SPA `.env` files are gitignored and must stay that way. Secrets
> (`APP_ENCRYPTION_KEY`, `HMAC_SECRET_KEY`, `JWT_*`, `DB_PASSWORD`, `SETUP_BOOTSTRAP_TOKEN`)
> should be delivered through a secret manager in production — see **Secret management** below.

Legend: **Required** = startup fails if unset. **Default** = value used when unset.
A blank Default means "unset ⇒ feature off / host-only".

---

## Required

The process refuses to start (with a clear error) if any of these is missing.

| Variable | Description |
|---|---|
| `APP_PUBLIC_HOSTNAME` | Public data-plane base URL — this is the **OIDC issuer** (`iss`) and must match the `/.well-known/openid-configuration` value. e.g. `https://identity-api.auth.example.com` |
| `APP_PRIVATE_HOSTNAME` | Private control-plane base URL (management API). e.g. `https://console-api.auth.example.com` |
| `APP_FRONTEND_IDENTITY_HOSTNAME` | Hosted identity (login) SPA host. e.g. `https://identity.auth.example.com` |
| `APP_FRONTEND_CONSOLE_HOSTNAME` | Admin console SPA host. e.g. `https://console.auth.example.com` |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_NAME` | PostgreSQL connection. |
| `DB_PASSWORD` | PostgreSQL password (loaded via the secret provider). |
| `JWT_PRIVATE_KEY` / `JWT_PUBLIC_KEY` | RS256 token-signing keypair, PEM (loaded via the secret provider). |
| `APP_ENCRYPTION_KEY` | AES-256 key for encryption-at-rest — **must be exactly 32 bytes** (loaded via the secret provider). Generate with `openssl rand -base64 32` and set as `base64:<value>`; production refuses a key made only of printable characters. |
| `HMAC_SECRET_KEY` | HMAC key for signed URLs (loaded via the secret provider). |

## Application & networking

| Variable | Default | Description |
|---|---|---|
| `APP_ENV` | `production` | `production` or `development`. **Defaults to `production` (secure by default)** — an unset value never silently downgrades security. `production` enforces DB SSL, gRPC TLS, and HTTPS secret stores, sends HSTS, and disables gRPC reflection; `DB_SSLMODE` `disable`/`allow`/`prefer` is rejected at startup (`require` only warns). Any other value fails startup (case-insensitive). Set `development` for local work (the dev compose and quickstart `.env` already do). |
| `APP_VERSION` | build-injected → `dev` | Overrides the version baked in via `-ldflags`. Not usually set by hand. |
| `MANAGEMENT_PORT` | `8082` | Management listener (health + `/metrics`). Keep INTERNAL. |
| `APP_CONSOLE_PORT` | `3000` | Console SPA server port. |
| `APP_IDENTITY_PORT` | `3001` | Identity SPA server port. |
| `CORS_ALLOWED_ORIGINS` | (empty) | Comma-separated extra allowed origins. Tenant/client origins are always allowed; wildcard is never combined with credentials. |
| `TRUST_ALL_PROXIES` | `false` | `true` trusts `X-Forwarded-For` from any hop (local development only). **Startup fails with it in production.** |
| `TRUSTED_PROXY_CIDRS` | production: loopback only; development: loopback + RFC1918/ULA | Comma-separated CIDRs (or IPs) whose forwarding headers are trusted for client-IP resolution. Set it to your ingress / load-balancer ranges in production, or every client is seen as the proxy's IP. The effective set is logged at startup. |
| `OUTBOUND_ALLOWED_CIDRS` | (empty) | Comma-separated CIDRs (or IPs) that server-side fetches may reach despite the default deny-list (loopback, private, link-local, CGNAT, unique-local, reserved). One policy for JWKS, discovery, webhooks, IdP calls, SMTP and SMS; tenants cannot change it. Use it for an internal mail relay or IdP. Parsed at boot: a malformed entry, or a range that contains a cloud metadata address (`169.254.169.254`, `fd00:ec2::254`, `100.100.100.200`, …), fails startup. `APP_ENV=development` also opens loopback. |
| `OUTBOUND_ALLOWED_HOSTS` | (empty) | Comma-separated host names whose resolved addresses server-side fetches may reach despite the deny-list; `*.corp.example` matches every subdomain (not the apex). IP literals belong in `OUTBOUND_ALLOWED_CIDRS`. Metadata names (`metadata.google.internal`, …) fail startup, and a cloud metadata address is refused whatever a listed name resolves to. |
| `PDP_POLICY_CACHE_TTL` | `60s` | How long the PDP (`/authorize`, policy bundles) may serve a principal's resolved policy set from Redis, and each replica its decoded in-process copy (IAM-034), counted from the database read. Every IAM change (policy, role-policy, service-policy, role assignment, membership) retires the cached sets at once through a version counter; the TTL only backstops a lost invalidation, so it must be between `0` (cache off) and `60s`. A Redis miss or error reads the database; it never allows. |
| `REFRESH_TOKEN_REUSE_WINDOW` | `24h` | How long a revoked (rotated-out) refresh token row is kept after `revoked_at`. Inside the window, replaying it revokes the whole token family; after the cleanup runner deletes it, a replay is a plain `invalid_grant` and the family is not revoked. Minimum `1h`. |
| `TRUSTED_PROXY_HOPS` | (unset) | Number of proxies in front of the app. When set, the client IP is the `X-Forwarded-For` entry that many places from the right (the address your outermost proxy saw), instead of the right-to-left walk that skips addresses inside `TRUSTED_PROXY_CIDRS`. Use it when the proxy range also contains clients (for example a VPN pool). Only consulted when the peer is a trusted proxy. |
| `WEBAUTHN_RP_ID` | (empty) | WebAuthn Relying Party ID (registrable domain). Browsers offer passkeys only under a domain name or `localhost`: with an IP address or a bare host name the server starts with passkeys off. Every origin under it (all surfaces + tenant subdomains) is allowed automatically — each ceremony's origin is validated against this RP ID at runtime. |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error`. |
| `SMS_GLOBAL_DAILY_LIMIT` | `10000` | Deployment-wide cap on SMS sends per UTC day, across every tenant, on top of each tenant SMS config `daily_send_limit`. Sends past it fail like a tenant budget does. `0` disables it. Counted in Redis (per replica when Redis is down). |
| `MANAGEMENT_TENANT_RATE_LIMIT_PER_MINUTE` | `600` | Platform ceiling on one tenant's requests to each management API route pattern (internal port), per minute. Applies whatever the tenant's own `rate_limit_config` says, `exempt_ips` included; tenants can only be stricter. `0` disables it. Counted in Redis; fails open when Redis is down. |
| `OAUTH_TOKEN_CLIENT_RATE_PER_MINUTE` | `600` | Successful `/oauth/token` (and, in its own bucket, `/oauth/introspect`) responses one client may receive per minute. Raise it for a backend that exchanges codes for all its users. Failed requests never count against it. Counted in Redis; fails open when Redis is down. |
| `OAUTH_TOKEN_FAIL_RATE_PER_MINUTE` | `10` | Failed token or introspection requests (bad secret, invalid grant) one IP may send per minute before it is answered 429. |
| `PUBLIC_RATE_PER_MINUTE` | `600` | Requests one IP address may send to the public API per minute, all paths together. An office, a school or a mobile network is one address; a sign-in takes about eight requests. Counted in Redis; fails open when Redis is down. |
| `AUTH_FAIL_RATE_PER_MINUTE` | `20` | Failed sign-ins, second factors, recovery codes and session renewals one IP address may send per minute and route before it is answered 429. Successful ones never count. |
| `AUTH_RATE_PER_MINUTE` | `10` | Requests per minute, route and IP address to the routes that create an account or send a message: sign-up, forgotten password, email verification, magic link and SMS codes. |
| `WEBUI_IMG_SRC_ORIGINS` | `https:` | Space-separated https sources the console and hosted login CSP `img-src` allows besides same-origin, `data:` and `blob:`. The default `https:` keeps off-platform tenant logos and client `logo_uri` rendering (as Auth0 and Keycloak do). To lock it down, list specific origins (e.g. `https://cdn.example.com`) or set it to `none` to allow uploaded, same-origin logos only. |
| `SHUTDOWN_DELAY_SECONDS` | `0` | On SIGTERM, seconds to keep serving after `/readyz` turns 503 and before the listeners close, so the load balancer stops routing here first. Set it to your load balancer deregistration time (5–15 s on Kubernetes) unless a `preStop` hook already sleeps. |

## Cookies

| Variable | Default | Description |
|---|---|---|
| `COOKIE_SECURE` | `true` | Set `false` only for local http dev; **rejected when `APP_ENV=production`**. |
| `COOKIE_SAMESITE` | `lax` | `lax` / `strict` / `none`; any other value fails startup. **Use `lax`** — as an IdP the session cookie must ride the cross-site redirects back from upstream providers; `strict` breaks federated SSO. |
| `COOKIE_DOMAIN` | (empty = host-only) | Set to a parent domain you fully control to share one session across sibling first-party surfaces. Setting it trades the `__Host-` prefix for `__Secure-`. |

## Database pool

| Variable | Default | Description |
|---|---|---|
| `DB_SSLMODE` | `disable` | Postgres sslmode. In production `disable`, `allow` and `prefer` are **rejected** (they can fall back to plaintext); `require` is accepted with a warning (no certificate check); use `verify-full`. |
| `DB_MAX_OPEN_CONNS` | `25` | Max open connections. |
| `DB_MAX_IDLE_CONNS` | `10` | Max idle connections. |
| `DB_CONN_MAX_LIFETIME_SEC` | `300` | Connection max lifetime (seconds). |
| `DB_STATEMENT_TIMEOUT_MS` | `30000` | Per-statement timeout (ms). |
| `MIGRATIONS_VALIDATE` | `strict` | What boot does when `schema_migrations` disagrees with this build: an applied migration whose SQL checksum differs from the code, a row with no checksum (a v0.1.0-era database), or an applied version this build does not know. `strict` (the default in every environment) refuses to start and names the migration. `warn` logs each problem at error level and starts anyway. **`warn` is dangerous**: the code then runs against a schema it was not written for, which can fail at runtime or corrupt data. Use it only to get a broken deployment up long enough to investigate, then remove it. Any other value fails startup. See the [operator runbook](../operations/operator-runbook.md#migration-checksums). |
| `MIGRATE_ON_BOOT` | `true` | `true` applies pending migrations when the server starts (standalone: one container is all you run). `false` only checks `schema_migrations` at boot: it refuses to start while this build has migrations the database has not applied, and logs, without refusing, migrations newer than the build (the previous release on the next release's schema). Set `false` in ecosystem and rolling deployments and run `auth migrate` once before each rollout. Anything other than a boolean fails startup. See [database migrations](database-migrations.md#running-migrations). |

## Redis (sessions, rate-limit, replay stores)

| Variable | Default | Description |
|---|---|---|
| `REDIS_ADDR` | `redis-db:6379` | Redis `host:port`, or a `redis://` / `rediss://` URL (rediss enables TLS with host-name verification). In production a non-TLS connection logs a warning. |
| `REDIS_PASSWORD` | (via secret provider) | Redis password; optional. |
| `REDIS_TLS` | `false` | `true` to dial Redis over TLS. |

## Event bus (optional)

| Variable | Default | Description |
|---|---|---|
| `RABBITMQ_URL` | (unset ⇒ AMQP disabled) | AMQP connection URL for outbound integration events. With `CONTROL_PLANE_ENABLED=true` it also carries the platform IAM change feed: every tenant's IAM change events, whatever its own routes (IAM-032, `docs/integration/core.md` §6). |

## CAPTCHA (optional)

| Variable | Default | Description |
|---|---|---|
| `CAPTCHA_SECRET` | (unset ⇒ CAPTCHA off) | Provider secret (reCAPTCHA/hCaptcha/Turnstile). Secret-bearing. |
| `CAPTCHA_VERIFY_URL` | `https://www.google.com/recaptcha/api/siteverify` | Verification endpoint. |
| `CAPTCHA_MIN_SCORE` | `0.5` | Minimum score (reCAPTCHA v3). |

## Secret management

Credentials are read through the configured provider, so the same binary works whether secrets
live in env vars or a vault. With the default `env` provider these are plain environment variables.

| Variable | Default | Description |
|---|---|---|
| `SECRET_PROVIDER` | `env` | `env` / `file` / `aws_ssm` / `aws_secrets` / `vault` / `gcp` / `azure_kv`. Credentials (DB, Redis, JWT, encryption and HMAC keys, `CAPTCHA_SECRET`, `RABBITMQ_URL`, ...) load through it; `VAULT_TOKEN` / `VAULT_SECRET_ID` are the provider's own bootstrap credentials and come from the environment. |
| `SECRET_PREFIX` | `maintainerd/auth` | Name prefix for secrets in external providers. |
| `SECRET_FILE_PATH` | `/run/secrets` | Directory for the `file` provider (Docker/K8s secrets). |
| `SECRET_STRICT` | `false` | `true` fails closed if a secret cannot be loaded from the provider. |
| `SECRET_REFRESH_PERIOD_SECONDS` | `300` | How often refreshable secrets are re-read. |
| `AWS_REGION` | `us-east-1` | For the AWS providers. |
| `GCP_PROJECT_ID` | (empty) | For GCP Secret Manager. |
| `AZURE_KEYVAULT_URL` | (empty) | For Azure Key Vault. |
| `VAULT_ADDR` | `http://localhost:8200` | Vault address. |
| `VAULT_TOKEN` / `VAULT_ROLE_ID` / `VAULT_SECRET_ID` | (empty) | Vault auth (token, or AppRole). |
| `VAULT_MOUNT` | `secret` | Vault KV mount. |
| `VAULT_SECRET_FIELD` | `value` | Field within a Vault secret. |

## Keys & rotation

| Variable | Default | Description |
|---|---|---|
| `APP_ENCRYPTION_KEYS_PREVIOUS` | (empty) | Comma-separated **decrypt-only** retired 32-byte keys (each may use the `base64:` form), kept during a rotation until `auth reencrypt` has moved every row to the new key ([how](../operations/operator-runbook.md#replacing-the-encryption-key)). |
| `JWT_KEY_ID` | `maintainerd-auth-key-1` | `kid` of the `JWT_PRIVATE_KEY` key. Give a replacement key a new `JWT_KEY_ID`: startup fails if the id already names a different key in `signing_keys`. |
| `SIGNING_KEY_ROTATION_DAYS` | `0` (off) | Rotate the signing key automatically once it has signed for this many days. The next key is published in JWKS an hour and a minute before it signs, and a superseded key stays published until every token it signed has expired (7 days and a minute after it stopped signing). One replica acts, under an advisory lock. Off by default, so a standalone deployment's keys change only when an operator rotates them; 90 is a reasonable value. A negative or non-numeric value fails startup. See the [operator runbook](../operations/operator-runbook.md#key-rotation). |

## Control plane (orchestrated deployments only — OFF by default)

The default deployment is **standalone**; leave these unset unless an orchestrator (core) drives this instance.

| Variable | Default | Description |
|---|---|---|
| `CONTROL_PLANE_ENABLED` | `false` | Enables the gRPC control plane. Turning it on **forces mTLS on** and implies `GRPC_ENABLED`. |
| `GRPC_ENABLED` | `false` | Enables the gRPC listener (implied by `CONTROL_PLANE_ENABLED`). |
| `GRPC_REQUIRE_MTLS` | `false` | mTLS on the gRPC listener. Forced `true` whenever the control plane is enabled. |
| `GRPC_TLS_CERT_FILE` / `GRPC_TLS_KEY_FILE` / `GRPC_CLIENT_CA_FILE` | (empty) | gRPC server cert/key and client CA (required when mTLS is on). |
| `GRPC_RATE_LIMIT_PER_MINUTE` | `600` | gRPC calls one principal (tenant + service, else client) may make per minute, counted in Redis so every replica shares it; on a Redis error each replica falls back to its own window of this size. A value below 1 falls back to the default: the gRPC surface is never unthrottled. |
| `PDP_RATE_LIMIT_PER_MINUTE` | `0` | When above 0, a separate per-principal budget for the decision point (`Authorize`, both `GetMyPolicyBundle` RPCs, `Introspect` over gRPC, and REST `POST /api/v1/authorize` and `GET /api/v1/services/me/policy-bundle`). `0` charges those calls to `GRPC_RATE_LIMIT_PER_MINUTE`. REST and gRPC share one count. The REST side needs Redis and fails open without it. |
| `GRPC_MAX_CONCURRENT_STREAMS` | `100` | Concurrent calls one gRPC connection may hold; clients queue the rest. Below 1 falls back to the default. |
| `INSTANCE_ROLE` | `system` | This instance's role. |
| `SETUP_BOOTSTRAP_TOKEN` | (unset ⇒ gRPC setup disabled) | Per-instance bootstrap credential. Gates the gRPC SetupService and every REST setup-wizard mutation (sent in the `X-Setup-Token` header; the console wizard asks for it). Unset: in production the REST wizard accepts only a direct loopback peer; development stays open. Use at least 32 random bytes. **Never log.** |
| `SETUP_WINDOW_TTL` | `30m` | How long the orchestrated setup surface stays open after boot. Must be a positive Go duration. |

## Observability

| Variable | Default | Description |
|---|---|---|
| `OTEL_ENABLED` | `false` | Enables OpenTelemetry logs/traces/metrics. |
| `OTEL_SERVICE_NAME` | `maintainerd-auth` | Service name in telemetry. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` / `OTEL_EXPORTER_OTLP_PROTOCOL` / `OTEL_EXPORTER_OTLP_INSECURE` | (SDK defaults) | Standard OTLP exporter settings, read directly by the OTel SDK. Consulted only when `OTEL_ENABLED=true`. |

## Miscellaneous / operational

| Variable | Default | Description |
|---|---|---|
| `INVITE_TTL_HOURS` | code default | Invitation link TTL (hours). |
| `GEOIP_DB_PATH` | (empty ⇒ GeoIP off) | Path to a MaxMind GeoIP DB for auth-event geolocation. |
| `MIGCHECK_DSN` / `MIGCHECK_FROM_APP_CONFIG` | (unset) | Migration-check tooling only; not needed at runtime. |
| `MAINTAINERD_DEV_LOG_OTP` | (unset) | **Dev only** — logs OTP codes. Never set in production. |

---

### Deprecated / removed — do NOT use

These older names are **no longer read** by the code. If you see them in an old `.env`, delete them.

| Old variable | Replacement |
|---|---|
| `ENV` | `APP_ENV` (legacy alias; prefer `APP_ENV` exclusively) |
| `ACCOUNT_HOSTNAME`, `AUTH_HOSTNAME` | `APP_FRONTEND_IDENTITY_HOSTNAME`, `APP_FRONTEND_CONSOLE_HOSTNAME` |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_CONNECTION_STRING` | `REDIS_ADDR` (+ `REDIS_TLS`) |
| `DB_TABLE_PREFIX` | (removed — no table prefixing) |
| `SMTP_HOST` / `SMTP_PORT` / `SMTP_USER` / `SMTP_PASS` / `SMTP_FROM_EMAIL` / `SMTP_FROM_NAME`, `EMAIL_LOGO_URL` | Email is now **per-tenant** DB config (`email_config`), not env. |
