# UIX-293: The event rows of a webhook's Events tab fail colour contrast

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (reproduced by Playwright, axe in case C-WHK-79) |
| Mode | Both |
| Component | `web/console/src/pages/webhooks/details/components/WebhookEvents.tsx` (the event key `<code>` and group captions use an `opacity-*` utility over the muted foreground) |
| Standard | WCAG 2.1 AA 1.4.3 (axe `color-contrast`) |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
Axe reports `color-contrast` (serious) on 90 nodes of the Events tab: the event key text in every row of every group.

## Evidence
- Case C-WHK-79: axe on `/webhooks/:id?tab=events` → `color-contrast` on `.divide-y.divide-border/60 > … > .opacity-…` rows.

## Impact / failure scenario
Low-vision users cannot read the event keys they are about to subscribe to.

## Recommended fix
Drop the opacity on the text (use the `text-muted-foreground` token, which meets 4.5:1 on the card background).

## Acceptance criteria
- [ ] The Events tab passes axe.
- [ ] Case C-WHK-79 passes without `knownBug`.

## Tests to add
- Remove the `knownBug('UIX-293', …)` line from `web/e2e/tests/console/webhooks/actions.spec.ts`.
