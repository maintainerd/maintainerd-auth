# UIX-292: Replay on a webhook's Deliveries tab replays the event to every active endpoint of the tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | High |
| Confidence | Confirmed (reproduced by Playwright, cases C-WHK-75 and C-WHK-76; server behaviour read in `handler_replay.go`) |
| Mode | Both |
| Component | `web/console/src/services/api/webhooks/index.ts:112-120` (`replayDelivery` posts only `event_id`), `internal/webhook/handler_replay.go:112-131` (no `webhook_endpoint_id` ⇒ `ReplayToAll`) |
| Standard | A control scoped to one endpoint acts on that endpoint |
| Found | QA run 2026-12-23, console Templates, Messaging, Security and Webhooks lane (lane C) |

## Summary
The Deliveries tab belongs to one endpoint and its rows say "Replay". The call it makes is `POST /webhook-replay {event_id}`. The server treats a body without `webhook_endpoint_id` as "replay to all active endpoints of the tenant", so one click re-delivers the event to every integration the tenant has.

## Evidence
- C-WHK-75: the Replay request body is `{ "event_id": … }`; the documented shape (and the handler's DTO) also carries `webhook_endpoint_id`.
- C-WHK-76: replaying an event the tenant does not have answers 200 and the console toasts "Delivery replay initiated", although the tenant has no such event and nothing was replayed.

## Impact / failure scenario
An operator replaying a failed delivery to one flaky endpoint duplicates the event at every other endpoint (payments, provisioning, audit sinks), which usually are not idempotent.

## Recommended fix
Pass the endpoint id: `replayDelivery(webhookId, eventId)` posting `{ event_id, webhook_endpoint_id }`. Consider making the server refuse a replay without an endpoint id unless the caller asks for "all" explicitly.

## Acceptance criteria
- [ ] The Replay request carries `webhook_endpoint_id` of the open endpoint.
- [ ] A replay the server refuses shows "Replay failed" with its reason.
- [ ] Cases C-WHK-75 and C-WHK-76 pass without `knownBug`.

## Tests to add
- Console: `WebhookDeliveries.test.tsx` (request body).
- Go: `handler_replay_test.go` case for a body without an endpoint id, if the server is tightened.
- Remove the `knownBug('UIX-292', …)` lines from `web/e2e/tests/console/webhooks/actions.spec.ts`.
