# PLT-047: The email and SMS config APIs store values the forms refuse: a padded host, a javascript: logo URL, a negative daily limit, a malformed From Number

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-MSG-12 and C-MSG-40) |
| Mode | Both |
| Component | `internal/notifier/validation_email_config.go` and `validation_sms_config.go` (no rule on `logo_url`, `daily_send_limit`, `from_number` format, or the provider/secret pairing), `service_email_config.go` / `service_sms_config.go` (values stored as sent) |
| Standard | Server rules are at least as strict as the form's |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The forms check these values; the API behind them does not, so any client that is not the console (and a person with a crafted request) can store them.

## Evidence
- `PUT /email-config {"logo_url":"javascript:alert(1)"}` → 200 (the logo URL is rendered into template mail as `{{.LogoURL}}`).
- `PUT /email-config {"host":"  smtp.qa.example  "}` → stored with the spaces (case C-MSG-12), which then fails to resolve at send time.
- `PUT /sms-config {"daily_send_limit":-5}` → 200; `{"from_number":"abc"}` → 200; `{"provider":"vonage","account_sid":"k"}` after a Twilio config → 200 without a new secret, so the stored Twilio secret is now paired with Vonage (case C-MSG-40).

## Impact / failure scenario
A negative daily limit is read as "no limit" by the send budget (PLT-003); a padded host or a bad number stops delivery; a switched provider keeps the previous provider's secret.

## Recommended fix
Trim host, username and addresses; accept only http(s) for `logo_url` (and cap it at 2048); require `daily_send_limit >= 0`; validate `from_number` as E.164; refuse a provider change that carries no secret.

## Acceptance criteria
- [ ] Each crafted request above is answered 400.
- [ ] Cases C-MSG-12 and C-MSG-40 pass without `knownBug`.

## Tests to add
- Go: `validation_email_config_test.go` / `validation_sms_config_test.go` rows for each rule.
- Remove the `knownBug('PLT-047', …)` lines from `web/e2e/tests/console/messaging/`.
