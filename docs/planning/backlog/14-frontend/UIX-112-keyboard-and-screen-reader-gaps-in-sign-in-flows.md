# UIX-112: Keyboard and screen-reader gaps in the sign-in flows

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Accessibility |
| Severity | Medium |
| Confidence | Confirmed (traced in code; no screen reader run) |
| Mode | Both |
| Component | `web/identity/src/pages/login/components/LoginMFAStep.tsx`, `web/identity/src/components/stepup/StepUpDialog.tsx`, `web/identity/src/pages/sms-login/SMSLoginPage.tsx`, `web/identity/src/components/form/FormPasswordField.tsx`, `web/identity/src/App.tsx`, `web/identity/eslint.config.js` |
| Standard | WCAG 2.2 AA: 2.1.1, 2.4.2, 2.4.3, 3.3.1, 4.1.2, 4.1.3, 2.2.1 |
| Found | Frontend audit 2026-12-03 |

## Summary
The field layer is solid (`FieldShell` wires `aria-describedby`, errors are `role="alert"`, layouts use `<main>`). The flows around it are not:
1. **Not forms**: MFA step, step-up dialog, SMS login, recovery, device, CIBA and consent use `onClick` buttons without a `<form>`, so Enter does not submit (`LoginMFAStep.tsx:181`, `StepUpDialog.tsx:248-255`, `SMSLoginPage.tsx:92-127`).
2. **Password visibility toggle removed from tab order** (`FormPasswordField.tsx:87`, `tabIndex={-1}`) and without `aria-pressed`.
3. **No focus management or page title on navigation**: route and step changes (password → MFA → change password) leave focus on a removed button; `document.title` is only the tenant title (`utils/branding.ts:442`), never the page.
4. **Option cards** in `StepUpDialog.tsx:197-210` have no `aria-pressed` / radio semantics (the login step has `aria-pressed`, `LoginMFAStep.tsx:118`).
5. **Time-limited toasts** carry errors (UIX-111).
6. **Status by colour**: icon chips rely on red/amber/green.
7. **No guardrails**: no `eslint-plugin-jsx-a11y`; no axe checks in tests.

## Impact
Keyboard and screen-reader users can be blocked at MFA or step-up, which the owner requires to work ("fully keyboard and screen-reader accessible").

## Recommended fix
1. Every step is a `<form onSubmit>` with a submit button; code inputs submit on Enter.
2. Toggle: reachable, `aria-pressed`, label "Show password".
3. A `useRouteAnnouncer()`: on route or step change set `document.title = "{Step} – {Company}"` and focus the step's `<h1>` (`tabIndex={-1}`).
4. Method choice as a `radiogroup` (shared component for login MFA and step-up).
5. Status icons get text; colour never the only signal.
6. Add `eslint-plugin-jsx-a11y` (recommended) and `vitest-axe` on every page test (UIX-118).

## Acceptance criteria
- [ ] Every sign-in step completes with keyboard only (Tab, Enter, Space).
- [ ] Each step change is announced and focus lands on its heading.
- [ ] axe: zero serious/critical violations on all auth and protocol pages.

## Tests to add
- Keyboard-only `user-event` tests for MFA, step-up, SMS; axe assertions.

## Related
UIX-111, UIX-118, UIX-203 (focus and invalid states), UIX-204 (identity contrast colour), UIX-205 (dark mode).

## Fix 2026-12-03
- Forms: every interactive sign-in step submits with Enter: login MFA step (UIX-107), SMS login and recovery (UIX-102), device code entry (UIX-108), and now the step-up dialog (`<form id="stepup-form">`, Verify is its submit button). Consent and CIBA are two-choice screens with explicit buttons.
- Password visibility toggle (`components/form/FormPasswordField.tsx`): back in the tab order (`tabIndex={-1}` removed), `aria-pressed` carries the state, one stable name "Show password", `aria-controls` the field, icons `aria-hidden`.
- Focus and title: new `components/auth/RouteAnnouncer.tsx` + `utils/focusPageHeading.ts`: after each route change focus moves to the page `<h1>` (made focusable with `tabindex=-1`) and `document.title` becomes "{heading} – {tenant}"; `LoginForm` does the same on in-page step changes (sign-in → MFA → set new password → link sent).
- Method choice: login MFA step and step-up dialog use `role="radiogroup"` / `role="radio"` + `aria-checked` (was `aria-pressed` on one, nothing on the other).
- In-flow errors are inline alerts instead of toasts on the pages touched by UIX-102/104/107/108/109.
Tests: `components/auth/keyboard.test.tsx` (toggle reachable by Tab, `aria-pressed` toggles with Enter; route change focuses the new heading and sets the title), `LoginForm.passwordChange.test.tsx` (focus lands on "Set a new password"), `LoginMFAStep.test.tsx` (Enter submits).

## Fix 2026-12-04
The open part (axe gate and jsx-a11y lint) was already on main via the UIX-118 commit `f986ff76`: `eslint-plugin-jsx-a11y` recommended in `web/identity/eslint.config.js`, `src/test/a11y.test.tsx` runs axe over every sign-in and protocol page (`npm run test:a11y`, its own CI step). Verified in this worktree: `npm run lint` passes with jsx-a11y (after fixing two pre-existing react-refresh errors under HYG-006) and the a11y suite passes. Nothing else open on this ticket.

**Tests:** `src/test/a11y.test.tsx` (existing) in the full identity run, single fork.

**DB:** none
