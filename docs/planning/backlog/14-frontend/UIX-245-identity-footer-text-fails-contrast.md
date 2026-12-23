# UIX-245: The identity app footer text fails the WCAG contrast ratio on every page

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, see Evidence) |
| Mode | Both |
| Component | `web/identity/src` page footer (class `text-muted-foreground/70`, "© 2026 Maintainerd") |
| Standard | WCAG 2.1 AA 1.4.3 (contrast) |
| Found | QA run 2026-12-23, identity Sign-in / Registration / Password reset / Logout lane |

## Summary
The footer line "© 2026 Maintainerd" is drawn in `text-muted-foreground/70` on the card background and axe reports `color-contrast` (serious) on it on every identity page.

## Evidence
- axe (WCAG 2.1 A/AA) on /login, /register, /forgot-password, /reset-password, /email-verification and the static pages: one `color-contrast` node, `.text-muted-foreground\/70`.
- The specs of this lane exclude that one node (`expectIdentityAccessible` in `web/e2e/lib/qa/hosted.ts`) with this ticket as the reason, so the rest of each page is still scanned.
- Also seen by the identity Sessions, MFA, Account, Consent and Deletion lane and the protocol lane: 2.96:1 on `LoginLayout.tsx` (`text-muted-foreground/70 text-xs`) in cases P-OAU-31, I-CON-11, I-CON-23, I-CON-24 and I-DEL-19.

## Impact / failure scenario
Low-vision users cannot read the footer; every identity page fails an automated accessibility gate until the node is excluded.

## Recommended fix
Use the full `text-muted-foreground` token (or darken the `/70` variant) so the footer reaches 4.5:1 in the light and dark themes.

## Acceptance criteria
- [ ] axe reports no `color-contrast` violation on the footer of any identity page.
- [ ] The `.text-muted-foreground\/70` exclusion in `expectIdentityAccessible` is deleted.

## Tests to add
- Delete the `exclude` in `web/e2e/lib/qa/hosted.ts` (`expectIdentityAccessible`); every K case then scans the footer.
