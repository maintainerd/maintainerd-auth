# PLT-041: A NUL byte in a list filter reaches Postgres and the API answers 500 instead of 400

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Input validation · Error handling |
| Severity | Low |
| Confidence | Confirmed — ZAP API scan and a manual request on the CI stack (TST-024, Fix 2026-12-07) |
| Mode | Both |
| Component | list handlers and filters on the control plane: `auth-events`, `auth-events/count`, `roles`, `tenants`, `webhook-endpoints` (seen); every query parameter copied into a `WHERE` value |
| Standard | OWASP ASVS 4.0.3 V5.1.3 (validate input at the trust boundary), V7.4.1 (generic error, no 5xx for client errors) |
| Found | Nightly ZAP API scan, 2026-12-07 |

## Summary
Postgres rejects a `0x00` byte in a text value (`SQLSTATE 22021`). The list filters pass query parameters to GORM unchanged, so `?name=a%00b` fails in the database and the handler answers `500 {"error":"Failed to fetch roles"}`. The response leaks nothing (no stack trace, generic message), but a client error becomes a server error: it pages operators, counts against error budgets, and an unauthenticated variant on the data plane would be a cheap way to fill the error log.

## Evidence
ZAP 2.17.1 API scan of `http://auth:8080` as the seeded admin, rule 100000-2 (Low), 5 instances, the attack `'"%00<scrIpt>alert(1);</scRipt>` in:
`GET /api/v1/auth-events?event_type=…`, `GET /api/v1/auth-events/count?event_type=…`, `GET /api/v1/roles?name=…`, `GET /api/v1/tenants?name=…`, `GET /api/v1/webhook-endpoints?status=…`.
By hand: `GET /api/v1/roles?name=a%00b` → `500 {"success":false,"error":"Failed to fetch roles"}`. Log: `failed to count auth events by type: ERROR: invalid byte sequence for encoding "UTF8": 0x00 (SQLSTATE 22021)` (`internal/authevent/repository_event.go:260`).

## Recommended fix
Refuse control characters at the boundary once, not per handler: a shared query-parameter check (or a middleware) that answers 400 when a value is not valid UTF-8 or contains `\x00`, used by every list filter; enum filters (`status`, `event_type`, `severity`) validate against their allowed values. Preserved behaviour: the generic error envelope, no SQL in responses.

## Acceptance criteria
- [ ] `?name=a%00b` (and the other filters above) answer 400 with the validation envelope.
- [ ] The ZAP API scan reports no 100000-2 on these routes.

## Tests to add
- A table test over the list handlers: NUL byte and invalid UTF-8 → 400.

## Related
TST-024 (cases 1–2).
