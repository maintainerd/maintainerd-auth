# UIX-246: Identity wizards and dialogs drop focus to the page body

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases I-MFA-56 and I-MFA-57) |
| Mode | Both |
| Component | `web/identity/src/pages/account/mfa/TOTPSetupPage.tsx` (step changes), `web/identity/src/pages/account/mfa/MfaShell.tsx` (`ConfirmRemoveDialog`), `web/identity/src/components/layout/AccountLayout.tsx` (no restore-focus hook) |
| Standard | WCAG 2.2 SC 2.4.3 Focus Order |
| Found | QA run 2026-12-23, identity MFA lane |

## Summary
- Pressing Enter on "Begin setup" swaps the step: the focused button is removed from the DOM and focus falls to `<body>`, so a keyboard or screen-reader user starts again from the top of the page for each of the three wizard steps.
- Closing a state-opened dialog (Remove authenticator app, Reset MFA) with Escape leaves focus on `<body>` instead of the button that opened it. The console fixed this with `useRestoreFocusAfterDialog` (UIX-236); the identity layout does not use it.

## Evidence
- Case I-MFA-56: after Enter on "Begin setup", `document.activeElement === document.body`.
- Case I-MFA-57: after Escape on the Remove dialog, `Remove authenticator app` is not focused.

## Impact / failure scenario
A keyboard-only person loses their place on every step and after every dialog; for a screen-reader user the context announcement is lost.

## Recommended fix
Move focus to the new step's heading (or first field) when the step changes, and port `useRestoreFocusAfterDialog` to `AccountLayout`.

## Acceptance criteria
- [ ] Focus is on the new step's heading or first control after each wizard step change.
- [ ] Closing a dialog returns focus to its opener.
- [ ] Cases I-MFA-56 and I-MFA-57 pass without `knownBug`.

## Tests to add
- Identity: unit tests for the hook and for the wizard step focus.
- Remove the `knownBug('UIX-246', …)` lines in `web/e2e/tests/identity/mfa/a11y.spec.ts`.

## Also found
Also seen: Escape on the Sign out everywhere dialog leaves focus on the body (I-SES-22), and closing a dialog on the devices/identities/data pages (I-ACC-115). The console fix is UIX-236.
