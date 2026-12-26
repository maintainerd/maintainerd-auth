# PLT-057: The database library logs statements with their values, outside the server's logger

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug · Security · Privacy |
| Severity | High |
| Confidence | Confirmed (production-mode server behind nginx, K4 smoke test) |
| Mode | Both |
| Component | `internal/platform/config/db.go` |

## Summary
GORM ran with its default logger. In production it printed a plain, coloured line to stdout for every failed or slow statement and for every lookup that found nothing, with the bound values in it: the email or username of each failed sign-in, and any other value a lookup used. The lines were not JSON, ignored `LOG_LEVEL`, and never passed the handler that redacts personal data (`internal/platform/logging`).

## Evidence
A clean install, setup and one sign-in wrote 364 such lines, for example `SELECT * FROM "users" WHERE lower(email) = lower('admin@k3.test') …`. After the fix the same run writes none.

## Acceptance criteria
- [x] Failed and slow (over 200 ms) statements go to the server's own logger, as JSON, with placeholders instead of values.
- [x] A lookup that finds nothing is not logged.

## Fix 2026-12-26
- `newGormLogger` gives GORM a logger on top of `slog`. Unit test: `TestGormLogger`.
