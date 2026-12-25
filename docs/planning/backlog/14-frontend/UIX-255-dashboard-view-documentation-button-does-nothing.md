# UIX-255: The dashboard's View Documentation button has no handler

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case C-DSH-07) |
| Mode | Both |
| Component | `web/console/src/pages/dashboard/DashboardPage.tsx` (the `<Button variant="ghost">` beside Create OAuth Client has no `onClick`) |
| Standard | No half-built features (docs/contributing/working-on-the-backlog.md) |
| Found | QA run 2026-12-23 (`docs/qa/reports/2026-12-23-a/`, console Setup, Tenants, Tenant settings and Dashboard areas) |

## Summary
"View Documentation" in the Application Access card is a button that does nothing: no new tab, no navigation.

## Evidence
- Case C-DSH-07 clicks it and waits two seconds for a new tab or a URL change: neither happens.

## Impact / failure scenario
A first-time admin clicks the obvious next step of the page and gets no response.

## Recommended fix
Open the product documentation in a new tab (`noopener,noreferrer`), or remove the button until there is a destination.

## Acceptance criteria
- [ ] The button opens the documentation, or is gone.
- [ ] Case C-DSH-07 passes without `knownBug` (or is deleted with the button).

## Tests to add
- Console: `DashboardPage.test.tsx`. Remove the `knownBug('UIX-255', …)` line from C-DSH-07 in `web/e2e/tests/console/dashboard/dashboard.spec.ts`.

## Fix
The destination of the documentation is not settled anywhere in the repository, ADRs or similar screens, so the button is removed (the ticket's second option) together with its unused catalog key; the Application Access card keeps Create OAuth Client. C-DSH-07 now asserts the card has no button without a destination. Vitest: `DashboardPage.test.tsx`.
