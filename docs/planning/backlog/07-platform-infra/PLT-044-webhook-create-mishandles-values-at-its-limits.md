# PLT-044: Webhook create stores max_retries 0 as 3, accepts timeout_seconds 0 and answers 500 to a URL over the column width

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-WHK-09, C-WHK-20 and C-WHK-22) |
| Mode | Both |
| Component | `internal/webhook/service_endpoint.go:180-196` (the model's GORM `default:3` / `default:30` replace a zero), `internal/webhook/validation_endpoint.go` (timeout minimum 1 is applied through a `*int` that the service then rewrites), the URL column width |
| Standard | A value inside the documented range is stored as sent |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The documented range for Max retries is 0–10 and for Timeout 1–120. A create with `max_retries: 0` answers 201 and returns `max_retries: 3`: GORM treats the zero value as "unset" and applies the column default. A create with `timeout_seconds: 0` is accepted (201, stored 30) instead of refused. A URL longer than the column answers 500 instead of 400.

## Evidence
- Case C-WHK-20: Max retries 0 in the form → the endpoint has 3.
- Case C-WHK-09: `POST /webhook-endpoints {"timeout_seconds":0,…}` → 201 (expected 400).
- Case C-WHK-22: a 2049-character https URL → 500 "Failed to create webhook endpoint" (the form allows 2048).

## Impact / failure scenario
There is no way to configure a webhook that never retries; an invalid timeout silently becomes the default; an oversized URL looks like a server fault.

## Recommended fix
Create the row with explicit columns (`Select("*")` / `Omit` the defaulted columns, or use pointer fields in the model) so zero is stored; make the DTO refuse `timeout_seconds` < 1 even when it is zero; add `validation.Length(0, 2048)` (rune length) on the URL.

## Acceptance criteria
- [ ] `max_retries: 0` is stored as 0; `timeout_seconds: 0` is answered 400; a URL over 2048 characters is answered 400.
- [ ] Cases C-WHK-09, C-WHK-20 and C-WHK-22 pass without `knownBug`.

## Tests to add
- Go: repository/service test for a zero retry count; validation test for the three rules.
- Remove the `knownBug('PLT-044', …)` lines from `web/e2e/tests/console/webhooks/form.spec.ts`.
