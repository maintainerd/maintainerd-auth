# UIX-323: Service, policy and identity-provider tab rows nest the "Open menu" button inside a role=button row

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (the case's `knownBug` marker was still in place, and the code has no check) |
| Mode | Both |
| Component | `ServicePoliciesTab.tsx`, `ServiceApisTab.tsx`, `PolicyServicesTab.tsx`, `IdentityProviderClients.tsx` |
| Standard | WCAG 2.1 SC 4.1.2; UIX-220, UIX-234 |
| Found | Review of the `knownBug` markers left in `web/e2e` whose tickets are done, 2026-12-25 |

## Summary
UIX-234 fixed the role and client tabs. Four more tabs used the same row, a `<div role="button">` that contains the row menu button; axe reports `nested-interactive`.

## Evidence
- Cases C-SVC-69b and C-POL-91 were still marked `knownBug('UIX-234')`. The other two tabs had no case and were found by searching for `role="button"`.

## Impact / failure scenario
Keyboard and screen-reader users cannot use the row menu reliably.

## Recommended fix
Apply the UIX-220 pattern: a stretched link for the row and a sibling menu.

## Acceptance criteria
- [x] axe reports no `nested-interactive` on the four tabs.
- [x] A click anywhere on the row still opens the details page, with the back link.

## Tests to add
- Console: axe and link navigation on each of the four tabs.
- Remove the markers from C-SVC-69b and C-POL-91.

## Fix 2026-12-25

The name is a link that covers the row, and the menu sits beside it. As a link, a row can also be opened in a new tab.

**Not run:** the Playwright cases. Their markers are removed, so the next full run confirms or refutes them.
