# UIX-258: Saving an email or SMS template shows the success toast twice

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-TPL-10 and C-TPL-40) |
| Mode | Both |
| Component | `web/console/src/hooks/useEmailTemplates.ts:72` and `useSmsTemplates.ts:72` (`useUpdateEmailTemplate` / `useUpdateSmsTemplate` call `showSuccess`) together with `EmailTemplateForm.tsx` / `SmsTemplateForm.tsx` `onSubmit` (calls `showSuccess` again) |
| Standard | One notice per outcome (the class of UIX-012) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The update hook announces the save, and the form announces it again with the same text. The two toasts stack on the bottom-right corner, over the form buttons and over the list the person lands on.

## Evidence
- Cases C-TPL-10 (email) and C-TPL-40 (SMS): after Update Template, `.Toastify__toast` filtered by "Email template updated successfully" counts 2.
- The status actions (activate/deactivate) toast once, so only the update path is affected.

## Impact / failure scenario
A double confirmation reads as two saves, covers the Cancel and Update buttons for as long as it stays (see case C-TPL-17, which has to wait for the toasts to close before it can click), and trips screen-reader live regions twice.

## Recommended fix
Keep the toast in the hook (the page does not need it) or in the page and drop it from the hook; do it for both template kinds.

## Acceptance criteria
- [ ] One success toast per save, for email and SMS templates.
- [ ] Cases C-TPL-10 and C-TPL-40 pass without `knownBug`.

## Tests to add
- Console: a hook test asserting one `showSuccess` call per update.
- Remove the `knownBug('UIX-254', …)` line from `web/e2e/tests/console/templates/form.spec.ts`.
