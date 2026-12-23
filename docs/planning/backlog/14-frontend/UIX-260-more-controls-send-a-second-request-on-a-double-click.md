# UIX-260: The IP rule dialog and the webhook event switches send a second request on a double click

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Low |
| Confidence | Confirmed (reproduced by Playwright, cases C-SEC-207, C-SEC-225 and C-WHK-71) |
| Mode | Both |
| Component | `web/console/src/pages/security/ip-restrictions/components/IpRuleDialog.tsx` (`handleFormSubmitWithStopPropagation`), `pages/webhooks/details/components/WebhookEvents.tsx` (subscribe switch) |
| Standard | One click, one write (docs/qa/README.md case F; UIX-219 and UIX-226 fixed the dialogs listed there) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The six dialogs of UIX-226 went through `useSubmitOnce`; these controls did not. A fast double click sends the request twice.

## Evidence
- C-SEC-207 / C-SEC-225: double click Add Rule / Update in the IP rule dialog → two POSTs (two rules) / two PUTs.
- C-WHK-71: double click a "Subscribe to …" switch → two POSTs to `/subscriptions`.

## Impact / failure scenario
A duplicate IP rule, a duplicated subscription call.

## Recommended fix
Run the two submit paths through `useSubmitOnce` (or disable the control synchronously on click).

## Acceptance criteria
- [ ] One request per double click on each control.
- [ ] Cases C-SEC-207, C-SEC-225 and C-WHK-71 pass without `knownBug`.

## Tests to add
- Console: component tests with a double click.
- Remove the `knownBug('UIX-260', …)` lines from `web/e2e/tests/console/{security,webhooks}/`.
