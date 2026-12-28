# UIX-360: The delivery list does not say why a delivery failed; a switched-off webhook still got replays

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (hands-on test, 2026-12-28) |
| Mode | Both |
| Component | internal/webhook, web/console/src/pages/webhooks |

## What happened
- A failed delivery showed "Pending · Response: N/A" and nothing else, whether the host name was wrong, the certificate was not trusted, the receiver was down or it answered 500.
- **Replay** sent the event to a webhook that is switched off, although the page says it gets nothing until it is activated again.
- A quarantined webhook did not say why it stopped or what to do.
- An event turned off for the whole organization looked switched on in the webhook and never came.
- The form said events are chosen "via the API"; they are chosen on the Events tab.
- `/webhooks` and `/event-routes` gave "Page not found".

## Fix
The answer's status is kept for failures too, and a missing answer is explained in plain words (`deliver_failure.go`; the raw error stays in the database because it can hold resolved addresses). States read Delivered, Failed, "Failed, will retry" or Waiting. Replay to a switched-off webhook is refused with the reason (Stripe does the same). Notices for quarantine and switched-off events. The two list addresses open the list.

## Proof
`TestFailureSummary`, `TestReplayService_ToSwitchedOffEndpoint`, `WebhookDeliveries.test.tsx`, `WebhookEvents.test.tsx`, `WebhookDetailsPage.test.tsx`; by hand with a real receiver.
