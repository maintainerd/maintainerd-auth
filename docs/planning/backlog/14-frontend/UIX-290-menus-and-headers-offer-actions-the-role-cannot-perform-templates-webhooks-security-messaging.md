# UIX-290: Template, webhook, security and messaging screens offer actions to a role that can only read

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, cases C-TPL-120, C-TPL-150, C-WHK-110, C-SEC-310, C-SEC-313, C-MSG-100) |
| Mode | Both |
| Component | `web/console/src/pages/branding/{email,sms}-templates/components/*Actions.tsx`, `pages/webhooks/components/WebhookActions.tsx`, `pages/webhooks/details/…/WebhookHeader.tsx`, `pages/security/*/…ViewPage.tsx` ("Configure"), `pages/security/ip-restrictions/components/IpRestrictionActions.tsx`, `pages/messaging/*/…DeliveryPage.tsx` ("Configure") |
| Standard | Controls the user cannot use are not offered (docs/qa/README.md case H; UIX-217 and UIX-233 fixed the same class for users, roles and clients) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
An admin whose role holds only the `…:read` permission of an area still sees its write controls: the row menu's "Edit Template"/"Edit Webhook", the "Configure" button of every security tab and of both messaging tabs, and the rule and webhook header actions. The server refuses the write (403) after the click; the configure routes of the security settings are gated by `:read` only, so the form opens too.

## Evidence
- C-TPL-120 / C-TPL-150: with `email-template:read` or `sms-template:read` the row menu lists "Edit Template".
- C-WHK-110: with `webhook-endpoint:read` the row menu lists "Edit Webhook" (and the header its actions).
- C-SEC-313: with `ip-restriction-rule:read` the IP Restrictions tab shows "Add IP Rule".
- C-SEC-310 and C-MSG-100: with `security-setting:read` / `email-config:read`+`sms-config:read` the tabs show "Configure", and `/security/<x>/configure` opens instead of "You don't have access".
- The browser's PUT/POST/PATCH/DELETE for each is answered 403 (cases C-TPL-121, C-TPL-151, C-WHK-111, C-SEC-311, C-SEC-313, C-MSG-101), so this is not an authorization hole.

## Impact / failure scenario
A read-only auditor is led into forms that cannot be saved and gets a 403 toast for the attempt.

## Recommended fix
Gate each control with `useCan("<res>:update|create|delete")` as the role and client menus do (UIX-233) and give the configure routes the `:update` rule in `lib/access.ts`.

## Acceptance criteria
- [ ] A read-only role sees no write control on the four areas, and the configure routes answer "You don't have access".
- [ ] The listed cases pass without `knownBug`.

## Tests to add
- Console: `access.test.ts` (configure routes need `:update`) and action-menu tests per area.
- Remove the `knownBug('UIX-290', …)` lines from `web/e2e/tests/console/{templates,webhooks,security,messaging}/`.
