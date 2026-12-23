# UIX-262: URL inputs are `type=url` in a form without `noValidate`: the browser's tooltip replaces the form's translated message and `aria-invalid`

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-WLI-17) |
| Mode | Both |
| Component | `web/console/src/components/inputs/FormUrlField.tsx`, the forms that use it (for example `WorkloadIdentityAddOrUpdateForm.tsx`) |
| Standard | WCAG 3.3.1 Error Identification and 3.3.3; the form's own yup messages |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-d/`), console Events, Audit logs, Monitoring and Workload identity lane |

## Summary
For a value that is not a URL at all ("accounts.google.com", "not a url") the browser blocks the submit with its own bubble ("Please enter a URL.") before react-hook-form runs, so the form's message ("Issuer URL must be an absolute URL…") and `aria-invalid` never appear. The bubble is in the browser's language, is not tied to the field for assistive technology in the same way, and disappears. The yup rule is dead for these values.

## Evidence
- Case C-WLI-17: submit the workload identity form with Issuer URL `not a url`: no POST, the issuer input is `:invalid`, and the Issuer URL group has no alert.

## Impact / failure scenario
Messages differ between URL fields and other fields, are not translated with the app, and are not announced like the other errors.

## Recommended fix
Render URL fields with `noValidate` on the form (or `type="text" inputMode="url"`) so the schema messages are the only ones.

## Acceptance criteria
- [ ] A non-URL value shows the schema's message on the field with `aria-invalid`.
- [ ] Case C-WLI-17 passes without `knownBug`.

## Tests to add
- Console: a form test with a non-URL value.
- Remove the `knownBug('UIX-262', …)` line from C-WLI-17.
