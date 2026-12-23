# UIX-316: The "This device" badge on Trusted Devices fails the AA contrast minimum

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, case I-ACC-73) |
| Mode | Both |
| Component | `web/identity/src/pages/account/devices/AccountDevicesPage.tsx:89-93` (`bg-primary/10 text-primary`) |
| Standard | WCAG 2.1 SC 1.4.3 Contrast (Minimum); axe `color-contrast` (serious) |
| Found | QA run 2026-12-23, identity Account lane (part 2) |

## Summary
The badge that marks the current browser on `/account/devices` is `text-primary` on `bg-primary/10`; axe reports `color-contrast (serious)` on the `span.rounded-full`. The current-session badge on the Sessions page uses the same pattern and should be checked with it.

## Evidence
- Case I-ACC-73: `color-contrast (serious): … 1 node(s): .rounded-full` on the device list with one trusted device.

## Impact / failure scenario
The only marker of which device is the current one is hard to read for low-vision users.

## Recommended fix
Use the semantic tokens that UIX-202 introduced (a solid or darker foreground on the tinted background) so the badge reaches 4.5:1 in both themes.

## Acceptance criteria
- [ ] axe reports no `color-contrast` violation on the Trusted Devices list.
- [ ] Case I-ACC-73 passes without `knownBug`; drop the `exclude: ['span.rounded-full']` in I-ACC-71.

## Tests to add
- Remove the `knownBug('UIX-316', …)` line in `web/e2e/tests/identity/account/devices.spec.ts`.
