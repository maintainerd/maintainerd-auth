# PLT-030: About 30 REST request bodies skip the DTO `Validate()` step, and email/phone rules exist in several different forms

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Medium |
| Confidence | Confirmed (inventory by script over `internal/*/handler_*.go` and `types.go`; service-side checks spot-checked for MFA, webhook, role status — not traced for every DTO) |
| Mode | Both |
| Component | `internal/mfa`, `internal/authn`, `internal/idp`, `internal/branding`, `internal/webhook`, `internal/event`, `internal/user`, `internal/oauth`, `internal/iam`, `internal/invite`, `internal/platform/valid` |
| Standard | OWASP ASVS 5.1.3–5.1.4 (validate all input at a trusted boundary, positive allow-lists); project rule `docs/contributing/code-structure.md:22,205-206` |
| Found | Re-audit 2026-11-28 |

## Summary
The project's own pattern is: request DTO in `types.go`, a `Validate()` method in `validation_<name>.go` (ozzo-validation), and the handler calls it right after decoding, answering `resp.ValidationError` on failure. Most CRUD endpoints follow it. A group of request bodies does not: they are decoded and handed to the service with no `Validate()`; some get an inline check in the handler, some only a "non-empty" check in the service, some none. The same field (phone, email, name, status) is therefore checked one way on one route and another way (or not at all) on the next.

## Evidence
Request DTOs that are decoded by a handler but have no `Validate()` method:
- MFA, `internal/mfa/types.go`: `TOTPVerifyRequestDTO`, `BackupCodeVerifyRequestDTO`, `WebAuthnNameRequestDTO` (`:99`, no length cap on `name`), `StepUpVerifyRequestDTO`, `SMSEnrollRequestDTO` (`:148`), `SMSVerifyRequestDTO`, `EmailOTPEnrollRequestDTO` (`:155`), `EmailOTPVerifyRequestDTO`, `MFAAdminResetRequestDTO`. Example `internal/mfa/handler_mfa.go:637-652`: `EnrollSMS` decodes and calls `h.mfaSvc.EnrollSMS(..., req.Phone)`; the service only checks `phone == ""` (`internal/mfa/service_mfa.go:1168`) before booking and sending an SMS. `EnrollEmailOTP` likewise only checks non-empty (`service_mfa.go:1367`).
- Login MFA, `internal/authn/types.go:8,18`: `MFALoginVerifyRequestDTO`, `MFALoginChallengeRequestDTO` (`internal/authn/handler_login.go:207-300`); `RefreshTokenRequestDTO`.
- Federation / IdP: `internal/idp/types.go` `FederationTokenRequestDTO`, `LinkIdentityRequestDTO`, `TestConnectionRequestDTO`; `internal/idp/handler_federation.go` `startIdentityLinkRequestDTO`, `completeIdentityLinkRequestDTO`.
- Branding: `internal/branding/types.go` `LoginTemplateCreateRequestDTO`, `LoginTemplateUpdateRequestDTO`, `LoginTemplateUpdateStatusRequestDTO`.
- Webhook: `internal/webhook/handler_subscription.go:90-130` — inline `if req.EventTypeUUID == ""`, the error says `event_type_uuid` while the JSON field is `event_type_id`, the string goes to `FindByUUID` without `uuid.Parse`, and the handler calls repositories directly. `internal/webhook/handler_replay.go` `replayRequestDTO`.
- Others: `internal/event/handler_config.go` `tenantEventTypeRequestDTO`; `internal/user/handler_user_consent.go` `WithdrawConsentRequestDTO`; `internal/oauth/handler_authorize.go` `ContinueAuthorizeRequestDTO`; `internal/iam/handler_role.go:293-306` decodes an anonymous `struct{Status string}` and checks the enum inline (other `…/status` endpoints use a DTO with `Validate()`).

Divergent primitives for the same field:
- Email: ozzo `is.Email` (9 call sites), `valid.IsValidEmail` (3), and a private copy of the regex in `internal/invite/validation_invite.go:11`.
- Phone: `valid.IsValidPhoneNumber` (`internal/platform/valid/valid.go:10`, used by user create), `validation.Length(1, 20)` only in `internal/authn/validation_sms_login.go:10-20`, nothing in MFA enrollment.

## Impact / failure scenario
- A malformed phone or email is accepted by MFA enrollment and an OTP is sent to it (SMS-pumping surface; MFA sends have a per-destination send throttle via `checkAndRecordOTPSend`, but no daily budget — see PLT-003), while the same value is refused by user create.
- Unbounded strings (credential names, template fields) reach the database; a value longer than the column comes back as a 500 instead of a 400.
- Every new endpoint has to remember its own checks; reviewers cannot rely on "the handler calls `Validate()`" as the boundary rule.

## Root cause
The DTO-`Validate()` convention is documented but not enforced, and the later-added flows (MFA, login MFA, federation linking, webhook subscriptions, login templates) put their checks in services or inline instead.

## Recommended fix
Keeps every route, request field name, DTO shape, response envelope and all existing service-side checks (they stay as defence in depth):
- Add a `Validate()` in `validation_<name>.go` for each DTO listed above, using the shared rules: `valid.IsValidEmail`, `valid.IsValidPhoneNumber`, `validation.In(...)` for enums, `validation.Length(…)` caps taken from the matching migration column sizes, `is.UUID` for UUID strings. Call it in the handler right after decode and answer `resp.ValidationError`.
- Replace the private email regex in `internal/invite/validation_invite.go:11` with `valid.IsValidEmail`; make SMS login use `valid.IsValidPhoneNumber` too.
- Fix the `event_type_uuid` / `event_type_id` message mismatch.

Open question (mark per DTO before changing behaviour): which phone formats the identity UI sends for MFA enrollment and SMS login. `valid.IsValidPhoneNumber` already allows `+`, spaces, dashes, dots and parentheses, so it should accept what user create accepts today — confirm against the UI before tightening to strict E.164.

## Acceptance criteria
- [ ] Every REST handler that decodes a request body calls the DTO's `Validate()` before the service.
- [ ] Email and phone are validated by the `internal/platform/valid` helpers everywhere; no package-local email regex remains.
- [ ] MFA SMS/email enrollment with a malformed destination returns 400 and sends nothing.
- [ ] Over-long `WebAuthnNameRequestDTO.Name` returns 400, not 500.

## Tests to add
- `validation_<name>_test.go` for each new `Validate()` (one sub-test per rule, per `docs/contributing/testing.md#validation-tests`).
- Handler tests for `EnrollSMS` / `EnrollEmailOTP`: malformed destination → 400 and the service mock is not called.
- A simple repo-level test (or lint script) listing `*RequestDTO` types decoded in handlers that lack `Validate()`, so the gap cannot reopen.

## Related
- ARC-005 (same rule implemented several times), ARC-006 (REST vs gRPC validation drift), PLT-003 (SMS cost controls), PLT-022 (body size cap).

## Fix 2026-11-28 (second pass)
Commit `3ac75570`. All routes, field names, envelopes and service-side checks are unchanged; the service checks stay as defence in depth.
- `Validate()` added (new `validation_*.go` files) and called right after decode in 24 handler sites, answering `resp.ValidationError`:
  - MFA: `TOTPVerify` (6-8 digits), `SMSEnroll`/`SMSVerify` (`valid.Phone`, code 4-10), `EmailOTPEnroll`/`EmailOTPVerify` (`valid.Email` ≤254, code 4-10), `StepUpVerify` (token, method, code ≤64).
  - authn: `MFALoginChallenge`, `MFALoginVerify`, `RefreshToken` (size cap only; the body token is optional for cookie clients).
  - idp: `FederationToken`, `LinkIdentity`, `TestConnection` (`is.URL` discovery), `startIdentityLink`, `completeIdentityLink`.
  - webhook `subscription`/`replay` (`is.UUID`), event `tenantEventType` (required UUID) and `eventRoute` (UUID when present: update sends only `enabled`), user `WithdrawConsent`, oauth `ContinueAuthorize`. The iam role-status anonymous struct is now `RoleSetStatusRequestDTO` with `Validate()`.
- One email and phone rule: `valid.Email` / `valid.Phone` (`internal/platform/valid/rules.go`, ozzo `StringRule`s over `IsValidEmail`/`IsValidPhoneNumber`). They replace all 9 `is.Email`/`is.EmailFormat` uses (`is.Email` also did a DNS MX lookup per request), the invite package's private regex, and SMS login's length-only phone check. The phone rule is the one user create already uses, so it accepts `+`, spaces, dashes, dots and parentheses (the ticket's open question): nothing the UI already sends to user create is newly refused.
- The webhook subscription error used to say `event_type_uuid`; validation now names the JSON field `event_type_id` (the event-route create message too).
- Dead DTOs removed instead of validated: the `LoginTemplate*` block (no route), `BackupCodeVerifyRequestDTO`, `WebAuthnNameRequestDTO`, `MFAAdminResetRequestDTO` (never decoded).
- Tests: `TestMFAHandler_EnrollRejectsMalformedDestination` (malformed phone or email → 400, service never called; failed on the old handler), `TestMFARequestDTOs_Validate` (one case per rule), and `TestHandlerRequestDTOsHaveValidate` (scans `handler_*.go` for `var req XRequestDTO` without a `Validate()`; the guard the ticket asks for). The mfa, authn, idp, webhook, event, user, oauth, iam, notifier, setup, invite, branding and valid packages pass.
Not covered: the SAML code exchange's anonymous `{code}` struct (it has an inline required check), and the service-level `Ensure*`/`BrokerResume` inputs, which are not REST bodies.
