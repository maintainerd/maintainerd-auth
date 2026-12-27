# Accessibility

## Target

The Maintainerd Auth Console targets **WCAG 2.1 Level AA**. It is the internal
admin surface, so the highest-priority conformance path is the entry point
(login landing) and the shared UI primitives reused across every management
screen.

## Measures in place

- Form fields wire `aria-invalid` + `aria-describedby` to their error/description
  ids across the shared form components (`FormInputField`, `FormPasswordField`,
  `FormSelectField`, `FormCheckboxField`, `FormSwitchField`, `FormDateField`,
  `FormFileUploadField`).
- Errors are surfaced in `role="alert"` regions; icon-only controls carry
  `aria-label`s; the password show/hide toggle is keyboard-reachable.
- Layouts use responsive breakpoints and data tables scroll rather than break.

## Automated verification

The browser suite ([`web/e2e`](../../e2e/README.md)) runs [axe](https://github.com/dequelabs/axe-core)
with the WCAG 2.1 A and AA rules on the console's screens, signed in, against the real server
(`expectAccessible` in `web/e2e/lib/qa/a11y.ts`). It also covers keyboard use and focus after a
dialog closes. CI runs it on every pull request and a violation blocks the merge.

## Known exceptions / gaps

- Nobody has checked the app with a screen reader yet; axe cannot replace that.
- Third-party WebAuthn / passkey browser prompts are outside the app's control.

Report accessibility issues via the process in [`../SECURITY.md`](../SECURITY.md)
or the repository issue tracker.
