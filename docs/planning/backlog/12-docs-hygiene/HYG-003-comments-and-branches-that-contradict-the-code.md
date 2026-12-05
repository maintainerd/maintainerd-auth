# HYG-003: Comments, a TODO and one error branch that say something the code does not do

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Tech debt · Docs |
| Severity | Low |
| Confidence | Confirmed (each traced; driver behaviour checked in `gorm.io/driver/postgres@v1.6.2`) |
| Mode | Both |
| Component | `web/console/src/services/api/oauth/index.ts`, `internal/federation/helpers.go`, `internal/platform/runner/key_rotation.go` |
| Standard | — |
| Found | Re-audit 2026-11-28 |

## Summary
Three spots where the text and the code disagree, so a reader is sent the wrong way:
1. The repo's only TODO says the backend `/oauth/token` does not set auth cookies. It does.
2. `isUniqueViolation` in federation checks for a `lib/pq` error, but the database driver is pgx, so the branch can never be true and its custom 409 message is never returned.
3. The in-memory key-rotation runner's comment says `cmd/server/workers.go` chooses between it and the DB runner. It never chooses it.

## Evidence
1. `web/console/src/services/api/oauth/index.ts:150-157`: `TODO(auth-cookies): the RP token endpoint (POST /oauth/token, authorization_code grant) does not yet honor X-Token-Delivery: cookie`. Backend: `internal/oauth/routes.go:127-130` wraps the default grant in `deliverAuthCookies(w, req, tokenHandler.Token)`; `internal/oauth/cookie_delivery.go:38-60` sets the httpOnly cookies when the header is present.
2. `internal/federation/helpers.go:28-40` uses `errors.As(err, *pq.Error)` with code 23505; callers `internal/federation/service_workload_identity_federation.go:347,417`. The DB is opened with `gorm.io/driver/postgres` v1.6.2 (`go.mod:61`), which is pgx-based (`postgres.go:12-14` in the module cache) with `TranslateError: true` (`internal/platform/config/db.go:28`), so errors are `*pgconn.PgError` wrapped as `gorm.ErrDuplicatedKey`. The generic backstop `internal/platform/response/response.go:191` still turns it into 409 "A record with these values already exists", so users see a vaguer message, not a 500. Elsewhere the repo uses `errors.Is(err, gorm.ErrDuplicatedKey)` (`internal/user/service_account.go:357`, `internal/idp/service_federation.go:1600`).
3. `internal/platform/runner/key_rotation.go:21-22` "see cmd/server/workers.go for the choice between them"; `cmd/server/workers.go:52-69` only ever starts the DB runner (and only when `JWT_PRIVATE_KEY` is unset — which PLT-017 shows never happens).

## Impact / failure scenario
Someone debugging console sign-in or the external-host cookie problem reads the TODO and goes looking for a missing backend feature. The federation branch looks tested and handled but is dead.

## Root cause
Comments were not updated when the code they describe changed; the pq check predates the switch to the pgx-based GORM driver.

## Recommended fix
1. Replace the TODO with one line: the backend sets httpOnly cookies on this grant when `X-Token-Delivery: cookie` is sent (`internal/oauth/cookie_delivery.go`).
2. Change `isUniqueViolation` to `errors.Is(err, gorm.ErrDuplicatedKey)`. This keeps the intended 409 and makes the specific message reachable. Keep `lib/pq` (still used for `pq.StringArray`).
3. Fix or delete the key_rotation.go comment together with ARC-018 (the runner itself is dead).
No other behaviour change.

## Acceptance criteria
- [ ] No TODO claims a backend gap that does not exist.
- [ ] Creating a duplicate workload identity federation name returns 409 with the federation-specific message.

## Tests to add
- Unit test: `isUniqueViolation(fmt.Errorf("x: %w", gorm.ErrDuplicatedKey))` is true.

## Related
ECO-032 (stale `iss` comment in `internal/app/issuer_allowlist.go:15-18`), ARC-018, ARC-021, PLT-017, HYG-001 (bcrypt comments)

## Fix 2026-11-28
1. `web/console/src/services/api/oauth/index.ts`: the `TODO(auth-cookies)` block is replaced by one line pointing at `internal/oauth/cookie_delivery.go` (the `/oauth/token` route wraps the default grant in `deliverAuthCookies`).
2. `internal/federation/helpers.go`: `isUniqueViolation` now returns `errors.Is(err, gorm.ErrDuplicatedKey)` (the pgx driver runs with `TranslateError`), so a duplicate workload identity federation name gets the specific 409 "a workload identity federation with this name already exists" on create and update. `lib/pq` stays imported elsewhere for `pq.StringArray`. Test `TestIsUniqueViolation` (`internal/federation/helpers_test.go`) — the wrapped `gorm.ErrDuplicatedKey` case failed before the fix.
3. `internal/platform/runner/key_rotation.go` no longer exists at HEAD `825d48dc`; nothing to fix.
- ECO-032 item: `internal/app/issuer_allowlist.go` is gone too (the issuer is now the single `APP_PUBLIC_HOSTNAME`, `jwt.IsSelfIssued`). The docs still described it: fixed `docs/contributing/architecture.md` (package table, `internal/app` file list, "accepted-issuer allowlist" sentence, also RS256→RS256/PS256) and `docs/features/cryptography-and-keys.md`. Trimmed a history comment in `internal/idp/service_federation.go` that referenced the allowlist.
- Tested: `GOMAXPROCS=2 go test -p 1 -count=1 ./internal/federation` → ok.
