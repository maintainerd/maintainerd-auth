# TST-025: At-rest encryption and log-redaction invariants are only unit-tested; no raw-row or flow-level log capture proof

| Field | Value |
|---|---|
| Status | 🟨 Partial (case 1 for TOTP and DCR, cases 6 and 8 open: time; a TOTP enrol needs a code generator in the harness, AMQP/webhook body and OTel span scans need a capturing exporter) |
| Type | Test gap |
| Severity | Medium |
| Tier | Integration · Unit |
| Component | `internal/platform/crypto/encrypt.go` (`EncryptString`, `IsEncryptedAtRest`, `SafeDecryptAtRest`, key rotation), call sites in `mfa`, `webhook`, `client`, `notifier`, `idp/encryption.go`, `oauth/startup_signing_key.go`, `oauth/service_register.go`; `internal/platform/logging`, `internal/event/amqp.go` |

## Summary
Several values must never sit in the database in plaintext:
- TOTP seeds;
- webhook signing keys;
- client credentials and registration access credentials;
- SMTP and SMS provider passwords;
- upstream IdP client credentials;
- signing private keys.

Several values must never reach logs or the AMQP bus: passwords, OTPs, bearer credentials, codes, verifiers.

Unit tests check the crypto helpers and some redaction handlers, but no test reads the **raw row** after a real create, or captures **all log output** during a real login, token or reset flow. A refactor that skips `EncryptString` on one path, or adds a debug log of a request body, would pass. Note: `SafeDecryptAtRest` (`encrypt.go:200`) implies plaintext values are tolerated on read, so silent plaintext writes would not be noticed.

## Current state
- Unit: `crypto/encrypt_test.go`; `encryption_test_setup_test.go` in client, webhook and notifier; `TestPIIRedactHandler_NeutralizesInjection` (logging); `TestRedactedOTP_DefaultRedacts` (security; skipped when `MAINTAINERD_DEV_LOG_OTP` is set, `otp_logging_test.go:12`); `amqp_redact_test.go`; `invite` "never serialised into audit payload"; `FuzzLogSafe` (authn).
- No integration test reads stored columns. No test asserts on the log stream of a full flow.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Integration: create each sensitive entity via its real service (TOTP enrol, webhook endpoint, confidential client, DCR client, SMTP config, SMS config, IdP with a client credential, rotated signing key) | the raw SQL `SELECT <col>` value satisfies `IsEncryptedAtRest`, ≠ plaintext, and carries the current key ID | ⬜ Todo |
| 2 | Key rotation: rotate the app encryption key; old rows still decrypt (`atRestDecryptionKeys`); new writes use the new key ID; a re-encrypt job (if any) converges | — | ⬜ Todo |
| 3 | Missing or short encryption key in production config | boot fails closed (no plaintext fallback) | ⬜ Todo |
| 4 | Client credential and registration access credential: stored hashed or encrypted per design; the API returns the value **once** at creation and never on GET or list | — | ⬜ Todo |
| 5 | Log capture (slog handler swap) during: password login, failed login, MFA verify, `/oauth/token` (code + refresh + client_credentials), reset request and redeem, magic link, DCR | no occurrence of the password, OTP, code, `code_verifier`, refresh/access/id credentials, client credential or `Authorization` header value (exact-string scan of captured JSON) | ⬜ Todo |
| 6 | Same for AMQP outbox payloads and webhook delivery bodies | — | ⬜ Todo |
| 7 | Same for error responses: no stack traces or SQL in 4xx/5xx bodies; `apperror` internal causes are not serialised | — | ⬜ Todo |
| 8 | Same for OpenTelemetry span attributes (`span.SetAttributes`) | no credentials or PII beyond IDs | ⬜ Todo |
| 9 | `MAINTAINERD_DEV_LOG_OTP` is refused or ignored when `APP_ENV=production` | — | ⬜ Todo |

## Harness / tooling needed
- TST-011 harness; a capturing `slog.Handler` installed via `logging` package hooks; an in-memory OTel exporter (`tracetest.NewSpanRecorder`).

## Done when
- [ ] Every sensitive column has a raw-row assertion
- [ ] The flow-level log/span/AMQP scan runs in the integration job

## Related
SECURITY-TEST-MATRIX rows 35–36; TST-011, TST-024.

## Fix 2026-11-28 (sweep 3)
Tests only, `tests/integration/at_rest_test.go` on real Postgres through the real API:
- Cases 1 and 4: a `client_secret_basic` client stores only a hash (no reversible copy); a `client_secret_jwt` client stores an at-rest envelope under the CURRENT key id that decrypts to the secret and does NOT open under another tenant's context; the secret is shown once at creation and never in GET client, GET config or the list; every `signing_keys` private half is non-PEM and opens under the configured key.
- Cases 5 and 7: `TestLogs_NoCredentialsInTheLogStream` swaps the process slog handler, then runs a failed login, a good login, code + PKCE, refresh and userinfo. The captured log stream contains none of: password, wrong password, session token, code, verifier, access/refresh/id tokens. Malformed requests to login, client create and token return no stack trace, SQL, `pq:`, `SQLSTATE` or `panic`.

Left open: case 1 for TOTP, webhook, SMTP/SMS config, IdP credentials and DCR; case 2 (key rotation), 3 (boot fails closed in production), 6 (AMQP/webhook bodies), 8 (OTel spans), 9 (`MAINTAINERD_DEV_LOG_OTP` in production).

## Fix 2026-12-03
Not advanced beyond TST-010 case 11 (reset credentials stored only as a digest) and TST-009 case 15 (backup codes hashed). Plan: extend `TestAtRest_SecretsAreEncryptedInTheirRows` to a TOTP enrolment, a webhook secret, SMTP/SMS config and an IdP client secret; case 2 by booting a second `app.App` with the old key in the decryption set; cases 3 and 9 as `config.Init` unit tests with `APP_ENV=production`.

## Fix 2026-12-04
Cases added (real stack):
- Case 1 (rest): `tests/integration/at_rest_more_test.go` `TestAtRest_ProviderSecretsAreEncryptedInTheirRows`: webhook signing secret (shown once as `signing_secret`), SMTP password, SMS auth token and upstream IdP client secret, each written through the real API: the raw column is an at-rest envelope under the current key id, opens under its row context, does not open under another tenant's, and the value never appears on GET (or in the update/create response for SMTP, SMS, IdP).
- Case 2: `tests/integration/at_rest_rotation_test.go` `TestAtRest_KeyRotationKeepsOldRowsReadable`: rotate `APP_ENCRYPTION_KEY` with the old key in the decrypt-only set → a webhook secret sealed under the old key still opens on a real relay delivery; a new endpoint's secret carries the new key id; with the old key dropped the delivery is dead-lettered "could not be decrypted" (never sent unsigned). No re-encrypt job exists; old rows stay on their key id.
- Case 3: already covered by `internal/platform/config/config_test.go` (missing / wrong-size / printable key in production fail `Init`).
- Case 9: `internal/platform/security/otp_logging_test.go` `TestDevOTPEcho_OnlyInDevelopment`.

**Bug found and fixed** (commits `fix(security): MAINTAINERD_DEV_LOG_OTP is ignored outside APP_ENV=development` and `fix(security): read APP_ENV for the OTP echo gate from config, not the environment`): `internal/platform/security/otp_logging.go:10,17` honoured `MAINTAINERD_DEV_LOG_OTP=true` in any environment, so a production deployment with the flag set logged every OTP (SMS log provider, delivery failures). `RedactedOTP` now echoes only when `config.AppEnv` is `development` (unset APP_ENV resolves to production), mirroring the `TRUST_ALL_PROXIES` rule. `TestDevOTPEcho_OnlyInDevelopment` drives `RedactedOTP` with the flag set in production (it returned the code before the fix).

**Tests:** `-tags integration -run 'TestAtRest_ProviderSecretsAreEncryptedInTheirRows|TestAtRest_KeyRotationKeepsOldRowsReadable' ./tests/integration/`; unit `./internal/platform/security`.

**DB:** none
