# UIX-249: The avatar URL and email inputs are type=url / type=email inside a validating form: text that is not a URL or address gets the browser's bubble, never the form's message

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases I-ACC-26 and I-ACC-19) |
| Mode | Both |
| Component | `web/identity/src/components/inputs/FormUrlField.tsx`, `FormEmailField.tsx` (`type="url"`, `type="email"`); the forms in `ProfileFormPage.tsx` and `ChangeEmailPage.tsx` are not `noValidate` |
| Standard | A field error is shown in the page's own words, on the field, counted and announced (docs/qa/README.md cases B and C) |
| Found | QA run 2026-12-23, identity Account and profile lane |

## Summary
Native constraint validation runs before react-hook-form. For `not a url` or `e2e.test/a.png` in Avatar URL, and `not-an-email` in the new email address, the browser shows its own tooltip (in the browser's language, not the catalog's) and the submit is silently stopped. The form's own messages ("Enter a full URL, starting with https://", "Enter a valid email address.") only appear for values the browser accepts but the regex does not (`ftp://…`, `a@b`), so the same field has two voices.

## Evidence
- I-ACC-26: Avatar URL `not a url` → no request, no inline error, `aria-invalid` unset; `ftp://x.test/a.png` → the inline message.
- I-ACC-19: `not-an-email` and `two words@e2e.test` → no request and no inline message; `a@b` → "Enter a valid email address."

## Impact / failure scenario
Unlocalised, unannounced validation feedback; the error summary and `aria-invalid` the other forms provide are missing.

## Recommended fix
Add `noValidate` to the forms (or use `type="text"` with `inputMode`), so the schema rules own the messages.

## Acceptance criteria
- [ ] Every invalid value shows the inline message and sets `aria-invalid`; no browser bubble.
- [ ] Case I-ACC-26 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-249', …)` line from I-ACC-26 in `profiles.spec.ts`; extend I-ACC-19 in `email.spec.ts` to assert the inline message for `not-an-email`.
