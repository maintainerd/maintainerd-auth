# PLT-006: Tenant-selectable `log` SMS provider writes full SMS bodies (OTP codes) and phone numbers to INFO logs in any environment

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/sms/factory.go`, `internal/notifier/validation_sms_config.go`, `internal/platform/logging/pii_handler.go`, migration `005_create_sms_config_table.go` |
| Standard | OWASP ASVS V7.1.1 (no credentials in logs), CWE-532 |

## Summary
`sms_config.provider` accepts `log`, which a tenant admin can set via `PUT /api/v1/sms-config` in production. The `log` provider writes the destination number and the complete message body at INFO. Bodies are rendered OTP templates (SMS login, MFA step-up, MFA enrolment, phone verification). The PII handler redacts by attribute **key** only, and neither `to` nor `body` is in its list. This sidesteps the dedicated `MAINTAINERD_DEV_LOG_OTP` safeguard, which exists precisely to keep OTPs out of deployed logs. Separately, `messagebird` is accepted by validation and the DB CHECK but not implemented, so every send for that tenant fails.

## Evidence
`internal/platform/sms/factory.go:74-84`:
```go
case "log", "":
    return &logProvider{}, nil
...
func (logProvider) Send(_ context.Context, to, body string) error {
    slog.Info("SMS (log provider)", "to", to, "body", body)
```
`internal/notifier/validation_sms_config.go:10`: `validation.In("twilio", "sns", "vonage", "messagebird", "log")`, with no environment gate.
Migration `005_create_sms_config_table.go:54`: the CHECK allows `'log'` and `'messagebird'`.
`internal/authn/service_sms_login.go:175-180`: the OTP is rendered into `msg` and passed to `provider.Send(ctx, phone, msg)`.
`internal/platform/security/otp_logging.go:5-10`: the documented rule that OTPs must never be logged in deployed environments. It is enforced only at the explicit `RedactedOTP` call sites.
`internal/platform/logging/pii_handler.go:13-36`: the redaction keys include `phone` but not `to` or `body`.
`internal/platform/sms/factory.go:69-80`: `NewProvider` has no `messagebird` case and returns `unknown provider`.

## Impact / failure scenario
A tenant admin selects `log` while testing, or leaves it from setup. Every SMS OTP for that tenant then lands in stdout, the log aggregator and OTLP. Anyone with log read access (platform operators, SIEM users, a compromised log pipeline) can complete SMS logins or MFA step-ups within the OTP TTL. A tenant admin cannot see platform logs, but the operator side gains takeover ability over that tenant's users, and phone numbers are leaked in clear.

## Root cause
A development convenience provider is exposed as a regular production option, and its logging bypasses both the OTP-echo guard and the redaction handler.

## Recommended fix
- Allow `log` only when `APP_ENV=development` (reject in validation and in `NewProvider`). Even then, pass the body through `security.RedactedOTP` or log only metadata (message length, template name).
- Add `to`, `recipient`, `body`, `otp`, `code` to the redaction key set (see PLT-014).
- Remove `messagebird` from validation and the CHECK until it is implemented, or implement it.

## Acceptance criteria
- [ ] `PUT /sms-config {"provider":"log"}` is rejected when `APP_ENV=production`.
- [ ] No OTP digits appear in log output from any SMS path, even in development, unless `MAINTAINERD_DEV_LOG_OTP=true`.
- [ ] `messagebird` is either supported end to end or not accepted.

## Tests to add
- Validation test for `log` under production versus development.
- Log-capture test: send an SMS OTP through the `log` provider and assert the code is absent from the captured JSON.

## Related
- PLT-003 (SMS controls), PLT-014 (PII/secret redaction gaps).

## Fix 2026-11-28 (second pass)
Commit `35a6c5b4`.
- `sms.NewProvider`: `"log"` and `""` return an error unless `config.AppEnv == "development"`. `""` matters most: a tenant with no SMS config used to fall through to the log provider in production. In development the log provider writes `security.RedactedOTP(body)` and the length, so the code appears only with `MAINTAINERD_DEV_LOG_OTP=true`.
- `SMSConfigUpdateRequestDTO.Validate`: `twilio|sns|vonage`, plus `log` only in development. `messagebird` (never implemented, every send failed) is removed from validation, from `chk_sms_config_provider` (migration 005) and from the console provider list (`SMSConfigPage.tsx`; not built, since npm is off-limits here).
- Tests: `TestNewProvider_LogProviderIsDevelopmentOnly` (replaces `TestNewProvider_EmptyDefaultsToLog`; production rejects `""` and `"log"`), plus `TestSMSConfigUpdateRequestDTO_Validate/messagebird_rejected` and `/log_only_in_development`. These fail on the old code. `TestNewProviderFromDB_EnforcesDailySendLimit` now sets development, since its row uses the log provider. The sms, notifier, authn, mfa, user and server packages pass.
- The `to`/`body` redaction keys are PLT-014.
Existing dev DB: recreate it, or `ALTER TABLE sms_config DROP CONSTRAINT chk_sms_config_provider, ADD CONSTRAINT chk_sms_config_provider CHECK (provider IN ('twilio','sns','vonage','log'));`.
