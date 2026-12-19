# UIX-230: The Default, Enabled and Allow token exchange switches and the Display order input of a client's Edit Connection have no accessible name

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, case C-CLI-155) |
| Mode | Both |
| Component | `web/console/src/pages/clients/details/components/ClientIdentityProviders.tsx:172-208` |
| Standard | WCAG 2.1 SC 1.3.1 Info and Relationships, SC 4.1.2 Name, Role, Value |
| Found | QA run 2026-12-19 (`docs/qa/reports/2026-12-19/`, console Roles and Clients areas) |

## Summary
The editor shows each label in a `<span>` next to a `<Switch>` or `<Input>` and ties neither together. The three switches are announced as unnamed switches and the number input as an unnamed spin button, so a screen-reader user cannot tell Default from Enabled.

## Evidence
- Case C-CLI-155: axe on the open editor reports the unnamed switches and the unlabelled input.

## Impact / failure scenario
Changing the default provider or token exchange (a security setting) is a guess for assistive-technology users.

## Recommended fix
Use `<Label htmlFor>` with ids (or `aria-labelledby`) for all four controls.

## Acceptance criteria
- [ ] Each control has an accessible name equal to its visible label.
- [ ] Case C-CLI-155 passes without `knownBug`.

## Tests to add
- Console: query the switches by role and name in the connection editor test.
- Remove the `knownBug('UIX-230', …)` line from case C-CLI-155.

## Fix 2026-12-19

The three switches and the display-order input of the connection editor take `aria-labelledby` pointing at their visible labels.
