# PLT-014: Emails, phone numbers, reset tokens and full request URLs reach logs and OTel traces because redaction is key-based and covers slog only

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/platform/logging/pii_handler.go`, `internal/platform/security/security.go` (`LogSecurityEvent`, rate-limit spans), `internal/platform/middleware/recovery.go`, `internal/platform/email/smtp.go`, `internal/platform/sms/*.go`, `internal/platform/cache/cache.go`, authn callers |
| Standard | OWASP ASVS V7.1.1-V7.1.2, GDPR Art. 5(1)(c), CWE-532, CWE-359 |

## Summary
`PIIRedactHandler` redacts only attributes whose **key** is in a fixed list (`email`, `phone`, `token`, …). It does not apply its own `RedactString` patterns to values, and it does not touch OpenTelemetry spans at all. Many call sites put sensitive values under unlisted keys: `user_id` (emails, phones), `identifier`, `to`, `url`, `body`, `email.to`, `sms.to`, `jti`. The result is routine PII in INFO logs and in traces, plus raw password-reset tokens in span attributes.

## Evidence
- Key list only, `internal/platform/logging/pii_handler.go:13-36`. Value scrubbing (`RedactString`, `:147`) is used only by `authevent`.
- `security.LogSecurityEvent` logs `"user_id", event.UserID` (`security.go:148`), and callers put raw emails or phones there:
  - `internal/authn/handler_magic_link.go:120` (every successful magic-link request), `:81`, `:98`
  - `internal/authn/handler_email_verification.go:77,94,112,128,176,193`
  - `internal/authn/service_login.go:237,282,296` (`usernameOrEmail`)
  - `internal/authn/service_sms_login.go:105` (phone)
  - `security.go:451-456,557-563` (`account_locked` logs `UserID: identifier` = `"<tenant>:<username/email>"`)
- Trace attributes (exported when `OTEL_ENABLED=true`, never redacted):
  - `security.go:412,469,517,617`: `attribute.String("identifier", identifier)`. `internal/authn/handler_reset_password.go:128` calls `CheckRateLimit(token)` with the **raw reset token**. Forgot-password, magic-link and email-verification pass raw emails.
  - `internal/platform/email/smtp.go:38-39`: `email.to`, `email.subject`.
  - `internal/platform/sms/twilio.go:32`, `vonage.go:32`, `sns.go:28`: `sms.to`.
  - `internal/platform/cache/cache.go:107,123`: `jti`. `:56,79,179,192`: `sub`.
- `internal/platform/middleware/recovery.go:20-21`: on panic, logs `"url", r.URL.String()` (query string included, for example OAuth `code`, magic-link `token`/`sig`). `request_id` comes from chi's `middleware.GetReqID`, which this app never sets, so it is always empty and the panic cannot be correlated.
- `SecurityContextMiddleware` (`security_middleware.go:83-91`) emits a `request_received` INFO event for every request, health probes included, doubling log volume next to the access log.

## Impact / failure scenario
Log and trace backends (often wider access, longer retention, third-party SaaS) accumulate a searchable index of user emails and phone numbers tied to IPs, plus live reset tokens. This creates GDPR minimisation and erasure problems (erased users remain in logs and traces) and gives insiders a reconnaissance aid. A reset token in a trace is not directly usable without its HMAC `sig` (signed-URL design), but it is still credential material outside the trust boundary.

## Root cause
Redaction is opt-in by naming convention. Security-event and rate-limit helpers use generic field names (`user_id`, `identifier`) for whatever the caller passes, and tracing has no redaction layer.

## Recommended fix
- In `PIIRedactHandler.Handle`, run `RedactString`-style value scrubbing (emails, bearer/JWT, E.164 phones) on every string attribute and the message. Extend the key list (`user_id` when it contains `@`, `identifier`, `to`, `recipient`, `body`, `otp`, `code`, `url`, `query`, `jti`).
- Never pass raw identifiers to `LogSecurityEvent`/spans. Pass a keyed hash (as `resetTokenLogRef` already does) or the user UUID.
- Add an OTel `SpanProcessor` that drops or hashes sensitive attribute keys, and remove `email.to`/`sms.to`/`identifier` attributes at the source.
- In the recovery middleware, log `r.URL.Path` only and read the request ID from `RequestIDKey`. Move it after `SecurityContextMiddleware`, or generate the ID first.
- Demote or sample `request_received`.

## Acceptance criteria
- [ ] A log-capture test across magic-link, email-verification, login failure, SMS send and lockout shows no email address, phone number or token in output.
- [ ] A span-recorder test shows no email, phone, reset token or JTI in attributes.
- [ ] Panic logs contain the path and a non-empty request ID, and no query string.

## Tests to add
- `pii_handler_test.go`: value-based redaction of an email under key `user_id` and an E.164 number under `to`.
- `tracetest.SpanRecorder` tests for `security.CheckRateLimit`, `smtpProvider.Send` and `twilioProvider.Send`.
- Recovery middleware test with `?token=abc` asserting the token is absent.

## Related
- PLT-006 (`log` SMS provider), 06-idp-users-privacy (GDPR erasure scope).

## Re-audit 2026-11-28
Still valid; `internal/platform/middleware/recovery.go:14-23` unchanged (`"url", r.URL.String()`, chi `GetReqID`). Also note: `RecoveryMiddleware` is mounted before `SecurityContextMiddleware` (`internal/server/router.go:318-322`), and on panic it answers `text/plain` via `http.Error` (`recovery.go:23`) instead of the JSON envelope every other error uses (`resp.Error`). When fixing the logging, answer with `resp.Error(w, 500, "Internal server error")` so clients always get JSON; panic recovery and stack logging stay as they are.

## Fix 2026-11-28
Partial — the recovery-middleware part (re-audit scope) is done:
- `RecoveryMiddleware` answers with `resp.Error(500, "Internal server error")` (JSON envelope, `no-store`) instead of `http.Error` plain text.
- It logs `path` (`r.URL.Path`) instead of `r.URL.String()`, so query-string codes and tokens never reach the panic log, and reads the request ID from the app's `RequestIDKey` (chi's `GetReqID` was always empty).
- `mountCommonMiddleware` now mounts it after `SecurityContextMiddleware` and `LoggingMiddleware`, so the ID is set and the access log records the 500. Panic recovery and stack logging are unchanged.
- Test: `TestRecoveryMiddleware_PanicLogAndJSONBody` (failed before: text/plain body, empty request_id, token in log).

Left open: value-based redaction in `PIIRedactHandler`, raw identifiers passed to `LogSecurityEvent`/span attributes (`identifier`, `email.to`, `sms.to`, `jti`), an OTel span redaction processor, and demoting `request_received`.

## Fix 2026-11-28 (second pass)
Rest done (commit `b7155819`):
- `PIIRedactHandler` scrubs the message and every string attribute with the `RedactString` patterns, now including E.164 phones (emails, bearer tokens and JWTs as before). An email under `user_id` or a phone under any key is redacted. New redacted keys: `identifier`, `to`, `recipient`, `body`, `jti`, `query`. Not added on purpose: `code` (the gRPC access log's status code), `url` (operational webhook URLs; the panic log already uses the path), `otp` (call sites already go through `RedactedOTP`, which honours `MAINTAINERD_DEV_LOG_OTP`).
- Removed at source rather than with a span processor: span attributes `identifier` (4 rate-limit helpers; this was where the raw reset token went), `email.to`, `sms.to` (twilio, sns, vonage), `jti` and `sub` (cache). `email.subject` stays.
- `request_received` is now a DEBUG log line instead of an INFO security event per request; the access log already records every request.
- Tests: `TestPIIRedactHandler_ScrubsValuesAndGenericKeys` and `TestCheckRateLimit_SpanCarriesNoIdentifier` (tracetest recorder). Both failed on the old code. The logging, security, cache, email, sms, middleware and authevent packages pass.
Not done: passing keyed hashes instead of raw identifiers into `LogSecurityEvent` (the value scrub now covers emails and phones there), and a generic OTel span-redaction processor.
