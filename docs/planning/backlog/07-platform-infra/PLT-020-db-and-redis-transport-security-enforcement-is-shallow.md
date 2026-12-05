# PLT-020: Production DB check rejects only `sslmode=disable` (allowing downgradeable or unverified TLS), Redis TLS is never enforced, and `REDIS_ADDR=rediss://…` breaks dialing

| Field | Value |
|---|---|
| Status | ✅ Done (Redis plaintext in prod warns, not refused) |
| Type | Security |
| Severity | Low |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/config/db.go`, `internal/platform/config/redis.go` |
| Standard | OWASP ASVS V9.2.2 (TLS to backends, with certificate validation); CWE-295, CWE-319 |

## Summary
In production the only DB transport check is `DBSSLMode == "disable"`. `allow` and `prefer` fall back to plaintext under an active attacker, and `require` encrypts without verifying the server certificate, so it can be intercepted by an on-path attacker. Only `verify-full` gives authenticated TLS. Redis (sessions, rate limits, JTI denylist, refresh-replay cache) has no production TLS requirement at all. The code also tries to enable TLS when `REDIS_ADDR` starts with `rediss://`, but passes that URL verbatim as `Options.Addr`, which go-redis dials as `host:port`, so connection fails. The Postgres keyword DSN interpolates `DB_PASSWORD` unquoted, so passwords containing spaces, quotes or backslashes (common in generated secrets) break the connection string.

## Evidence
`internal/platform/config/db.go:19-21`:
```go
if AppEnv == "production" && DBSSLMode == "disable" {
    return nil, fmt.Errorf("database SSL is disabled (DB_SSLMODE=disable) — not allowed in production")
}
```
`db.go:71-74`: `"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s options='-c statement_timeout=%d'"`. The password is not quoted or escaped.
`internal/platform/config/redis.go:95-112`:
```go
addr := GetEnvOrDefault("REDIS_ADDR", "redis-db:6379")
...
opts := &redis.Options{
    Addr:     addr,
...
useTLS = useTLS || strings.HasPrefix(addr, "rediss://")
```
No production check on `useTLS`. The runbook (`operator-runbook.md` "Kubernetes") and release preflight K8 ask operators for `DB_SSLMODE=require` and `REDIS_TLS=true`, and `require` does not authenticate the server.

## Impact / failure scenario
In cloud networks where DB/Redis traffic crosses shared infrastructure, an on-path attacker can downgrade (`prefer`) or intercept (`require`) Postgres sessions, and read or alter Redis traffic in clear. That traffic includes session state, refresh-replay payloads (token sets) and rate-limit counters (resetting lockouts). Operators who use the `rediss://` URL form get a startup failure rather than TLS.

## Root cause
Minimal deny-list checks instead of an allow-list of acceptable secure modes. URL and option parsing is half-implemented.

## Recommended fix
- In production, require `DB_SSLMODE ∈ {verify-full}` (or `verify-ca` plus a documented reason). Support `DB_SSLROOTCERT`. Update the runbook and preflight from `require` to `verify-full`.
- Parse `REDIS_ADDR` with `redis.ParseURL` when it has a scheme (sets `Addr`, TLS, `ServerName`). In production, require TLS unless the address is loopback or an explicit override is set.
- Build the DSN with `pgx`'s `pgconn.ParseConfig` / URL form, or quote and escape values (`'` → `\'`, `\` → `\\`).

## Acceptance criteria
- [ ] `APP_ENV=production` with `DB_SSLMODE=prefer` or `require` fails startup (or warns loudly behind an explicit override).
- [ ] `REDIS_ADDR=rediss://host:6380` connects over TLS with hostname verification.
- [ ] A DB password containing a space and a single quote connects successfully.

## Tests to add
- `db_test.go`: sslmode allow-list table test, and DSN escaping test.
- `redis_test.go`: `rediss://` URL parsing produces `Addr=host:port` and a non-nil `TLSConfig`.

## Related
- PLT-012 (APP_ENV validation), PLT-019 (DSN `options` with PgBouncer).

## Fix 2026-11-28 (second pass)
Commit `e3330e44`.
- `checkDBSSLMode`: in production, `disable`, `allow`, `prefer` (and empty) fail startup. `verify-full`/`verify-ca` pass. `require` passes with a WARN (encrypted, certificate not verified). That is the ticket's "warn loudly" option without adding a new override variable, so existing `require` deployments keep starting. The runbook, preflight, env reference and README now say `verify-full`.
- `redisOptions`: a `REDIS_ADDR` with a scheme goes through `redis.ParseURL`, so `rediss://host:6380/2` sets the address, the DB and TLS with `ServerName`. `REDIS_TLS=true` with `host:port` also sets `ServerName`, and TLS 1.2 is the minimum. The connect error and log print `opts.Addr`, never the URL (which could carry a password). A plaintext Redis in production logs a WARN; it is not refused (in-cluster plaintext Redis is common, and refusing needs an owner decision).
- `GetDBConnectionString`: every value is single-quoted with `\` and `'` escaped.
- Tests: `TestGetDBConnectionString` (new quoted form, plus a password with a space, quote and backslash round-tripping through `pgconn.ParseConfig`), `TestCheckDBSSLMode`, `TestRedisOptions` (rediss URL → host:port, DB 2, TLS ServerName; `REDIS_TLS`; plain; invalid URL). All fail or do not build on the old code. The config package passes.
Not done: `DB_SSLROOTCERT` support (libpq's `sslrootcert` can still be set through the standard `PGSSLROOTCERT` environment variable).
