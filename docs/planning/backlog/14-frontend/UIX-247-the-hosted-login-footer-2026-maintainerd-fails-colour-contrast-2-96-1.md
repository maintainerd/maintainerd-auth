# UIX-247: The hosted-login footer "© 2026 Maintainerd" fails colour contrast (2.96:1) on every page that uses LoginLayout

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright + axe, case P-OAU-31) |
| Mode | Identity |
| Component | `web/identity/src/components/layout/LoginLayout.tsx:432` (`text-muted-foreground/70 text-xs`) |
| Standard | WCAG 2.1 AA 1.4.3 Contrast (Minimum), 4.5:1 for normal text |
| Found | QA run 2026-12-23, protocol lane (OAuth/OIDC endpoints, browser legs) |

## Summary
The copyright line under the card is rendered with `text-muted-foreground/70` at 12.75 px. axe measures foreground `#89919d` on `#f6f7f9` at 2.96:1, below the 4.5:1 that WCAG 2.1 AA asks for normal-size text. The footer is part of the layout every hosted-login page shares, so every axe scan of a hosted-login page (case K) reports it until it is fixed or excluded.

## Evidence
- Case P-OAU-31: open `/oauth/authorize?...&redirect_uri=https://evil.example/cb` (the "Authorization unavailable" page) and run axe (WCAG 2.1 A/AA): one violation, `color-contrast (serious)`, node `<span class="text-muted-foreground/70 text-xs">© 2026 Maintainerd</span>`, "Element has insufficient color contrast of 2.96 (foreground color: #89919d, background color: #f6f7f9, font size: 9.6pt, font weight: normal). Expected contrast ratio of 4.5:1".
- The same node is on the login, MFA, consent and account pages that render `LoginLayout`.

## Impact / failure scenario
Low-vision users cannot read the line; every identity-page accessibility scan fails on the same node, which hides new violations behind a known one.

## Recommended fix
Drop the `/70` opacity so the footer uses `text-muted-foreground` (check it reaches 4.5:1 on `#f6f7f9`), or darken the token. Do not exclude the node from axe.

## Acceptance criteria
- [ ] The footer text meets 4.5:1 on the default branding background and on a custom one (`contrastColor` path).
- [ ] An axe scan of the authorize error page, login and MFA pages reports no `color-contrast` violation.

## Tests to add
- Remove the `knownBug('<ID>', …)` line from P-OAU-31 in `web/e2e/tests/identity/protocol/authorize.spec.ts`.

## Also found
Also hit by the account-deletion and consent lanes, which exclude this node from axe with this ticket as the reason (I-DEL-16, I-DEL-19, the I-CON scans).
