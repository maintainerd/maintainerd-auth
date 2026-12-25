# UIX-289: After a save, the browser Back button reopens the edit form as dirty: Cancel asks to discard changes nobody made

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-TPL-17 and C-TPL-47) |
| Mode | Both |
| Component | `web/console/src/pages/branding/email-templates/form/EmailTemplateForm.tsx:84-100` and `…/sms-templates/form/SmsTemplateForm.tsx` (`initialized` ref and `reset` from the cached query); `useUnsavedChangesGuard(isDirty)` |
| Standard | The unsaved-changes guard prompts only for real edits (docs/qa/README.md case J) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
Save a template (the console goes to the list), press the browser Back button: the edit form opens showing the saved values and no request is sent, but pressing Cancel brings up "Discard changes?" as if the person had typed.

## Evidence
- Case C-TPL-17 (email) and C-TPL-47 (SMS): update the subject, wait for the success toast, `history.back()` → the form shows the saved subject; Cancel opens the discard dialog.

## Impact / failure scenario
A harmless prompt, but it teaches people to ignore the guard, and the same flow after a create (UIX-239) was already one of the traps of the policy form.

## Recommended fix
Reset the form from the freshly fetched record whenever the cached data changes (or key the form on the record's `updated_at`), so the defaults match what is shown.

## Acceptance criteria
- [ ] Back after a save shows a clean form: Cancel leaves without a prompt.
- [ ] Cases C-TPL-17 and C-TPL-47 pass without `knownBug`.

## Tests to add
- Console: form test (mount with stale cached data, then fresh data; `isDirty` is false).
- Remove the `knownBug('UIX-289', …)` line from `web/e2e/tests/console/templates/form.spec.ts`.
