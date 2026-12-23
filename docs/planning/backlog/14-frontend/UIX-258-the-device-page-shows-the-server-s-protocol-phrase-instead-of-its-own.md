# UIX-258: The device page shows the server's protocol phrase instead of its own "not valid or expired" copy

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (Playwright, case I-CON-46) |
| Mode | Both |
| Component | `web/identity/src/pages/oauth/device/OAuthDevicePage.tsx:41` (`errorMessage(err, t('oauth.device.invalidCode'))`); `internal/oauth/validation_device.go`, `service_device.go` (messages) |
| Standard | An error shown to the user states the reason in the product's wording (docs/qa/README.md cases G, L) |
| Found | QA run 2026-12-23, identity Consent and grants lane |

## Summary
`errorMessage(err, fallback)` prefers the server's message, so the page's own copy ("This code is not valid or has expired. Check the code on your device.") is never shown. An unknown code prints `invalid or expired user_code` (a protocol phrase with the field name `user_code`); a malformed code (for example `A`) prints a bare `Validation failed`.

## Evidence
- Case I-CON-46: enter `NOPE-NOPE` on `/device` → alert `invalid or expired user_code`; enter `A` → alert `Validation failed`.
- `oauth.device.invalidCode` exists in the catalog but is only the fallback when the response has no message.

## Impact / failure scenario
A person who mistyped the code on their TV sees a developer phrase, or a message that names no problem, in English only (the server wording is not translated), instead of the translated hint that tells them to check the code on their device.

## Recommended fix
For the lookup call, map any 400/404 to `oauth.device.invalidCode` (the status is the signal, not the server text), and keep the server text for 5xx and rate-limit answers.

## Acceptance criteria
- [ ] An unknown, expired or malformed user code shows the `oauth.device.invalidCode` copy.
- [ ] Case I-CON-46 passes without `knownBug`.

## Tests to add
- Remove `knownBug('UIX-258', …)` from case I-CON-46 in `web/e2e/tests/identity/consent/device.spec.ts`.
