# UIX-284: The email and SMS template forms accept whitespace-only content, and the email subject has no maximum

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-TPL-08, C-TPL-21 and C-TPL-38) |
| Mode | Both |
| Component | `web/console/src/pages/branding/email-templates/form/EmailTemplateForm.tsx:36-42` and `…/sms-templates/form/SmsTemplateForm.tsx:36-40` (yup schemas: `.required()` on untrimmed strings, no `.max()` on `subject`) |
| Standard | Client rules are at least as strict as the server (docs/qa/README.md cases B and D) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
`required()` accepts a string of spaces, so a template body or message made only of spaces passes the form. The email subject schema has a minimum (3) but no maximum, while the server refuses more than 255 characters, so a longer subject is sent and refused only after the round trip.

## Evidence
- Case C-TPL-08 (email and SMS): the last body field set to five spaces, Update Template → one PUT is sent and the template is saved with a blank body. The form must show "… is required" and send nothing.
- Case C-TPL-21: a 256-character subject is sent (PUT answers 400 "Subject must be between 1 and 255 characters"); the form has no maximum to refuse it with.
- Case C-TPL-23 / PLT-046: the server accepts the same blank subject, so nothing downstream catches it.

## Impact / failure scenario
A blank subject or message is delivered to every user the template is used for (password reset, MFA and login codes). An over-long subject surfaces as a toast after the click instead of on the field.

## Recommended fix
Trim before `required` (`yup.string().trim().required(…)`) on every template field, and add `.max(255)` to the email subject (the server limit). Server side: see PLT-046.

## Acceptance criteria
- [ ] A body, message or subject of spaces shows its required message and sends no request.
- [ ] A 256-character subject is refused on the field before any request; 255 is accepted.
- [ ] Cases C-TPL-08, C-TPL-21 and C-TPL-38 pass without `knownBug`.

## Tests to add
- Console: `EmailTemplateForm.test.tsx` / `SmsTemplateForm.test.tsx` (whitespace-only, 255 and 256 characters).
- Remove the `knownBug('UIX-284', …)` lines from `web/e2e/tests/console/templates/form.spec.ts`.
