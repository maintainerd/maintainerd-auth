# Accessibility

## Target

The Maintainerd Auth Identity app targets **WCAG 2.1 Level AA**. Because this is
the public, end-user-facing surface (login, registration, MFA, recovery), the
authentication screens are treated as the highest-priority path for conformance.

## Measures in place

- **Announced errors** — form and auth errors are rendered in `role="alert"` /
  `aria-live` regions (e.g. `LoginForm`, `RegisterForm`, `RegisterInviteForm`,
  `VerifyEmailPage`, `MagicLinkPage`, `OAuthAuthorizePage`), so assistive tech
  announces failures without a focus change.
- **Selected-state semantics** — the MFA method picker (`LoginMFAStep`) exposes
  `aria-pressed` on its option buttons.
- **Labels & keyboard reachability** — inputs are associated with visible labels;
  interactive controls are reachable and operable by keyboard.
- **Responsive** — a `viewport` meta tag is set and layouts use responsive
  breakpoints down to mobile widths.
- **No color-only signaling** — status is conveyed with text/icons in addition to
  color.

## Automated verification

The browser suite ([`web/e2e`](../../e2e/README.md)) runs [axe](https://github.com/dequelabs/axe-core)
with the WCAG 2.1 A and AA rules on the sign-in, sign-up, recovery, consent and account
screens, against the real server (`expectAccessible` in `web/e2e/lib/qa/a11y.ts`). It also
covers keyboard use and focus. CI runs it on every pull request and a violation blocks the merge.

## Known exceptions / gaps

- Nobody has checked the app with a screen reader yet; axe cannot replace that.
- Third-party WebAuthn browser prompts are outside the app's control.

Report accessibility issues via the process in [`../SECURITY.md`](../SECURITY.md)
or the repository issue tracker.
