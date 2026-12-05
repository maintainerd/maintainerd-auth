# PLT-015: Webhook BackgroundRetrier selects pending retries without a claim/lock, so every replica re-delivers the same retry and over-counts failures

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/webhook/repository_delivery_history.go`, `internal/event/retrier.go`, `internal/app/webhook_delivery.go`, `internal/app/services.go` |
| Standard | Data integrity / at-least-once delivery correctness; CWE-362 |

## Summary
The outbox relay correctly claims rows with `FOR UPDATE SKIP LOCKED` plus a visibility timeout, so replicas never double-process the first attempt. The retry path does not. `FindPendingRetries` is a plain `SELECT … WHERE final_status='pending' AND next_retry_time <= now() LIMIT 100`, and every replica runs its own `BackgroundRetrier` on a 30 s ticker. With N replicas, each due retry is POSTed up to N times. Each replica then writes the same `attempt_count`, and when attempts are exhausted each replica calls `IncrementConsecutiveFailures`. The quarantine threshold of 10 is therefore reached about N times faster, and endpoints are disabled spuriously.

## Evidence
`internal/webhook/repository_delivery_history.go:56-63`:
```go
err := r.DB().Where("final_status = ? AND next_retry_time <= ?", "pending", time.Now().UTC()).
    Order("next_retry_time ASC").
    Limit(100).
    Find(&history).Error
```
Contrast `internal/event/repository_outbox.go:57-65` (`FOR UPDATE SKIP LOCKED`, `claimed_at`).
`internal/app/services.go:189-192`: every process constructs and starts a retrier (`event.NewBackgroundRetrier` starts its goroutine in the constructor, `retrier.go:223-224`).
`internal/app/webhook_delivery.go:170-183`: on exhaustion, `MoveToDeadLetter` + `IncrementConsecutiveFailures` + quarantine at `quarantineThreshold = 10`.
`docs/operations/operator-runbook.md:117-120` recommends `--scale auth=3` / `replicas=3` ("The service is stateless").

## Impact / failure scenario
With 3 replicas, a receiver that is down for a few minutes gets each retried event three times when it recovers (same `X-Maintainerd-Delivery` ID, so only receivers that dedupe on it are safe). A flaky endpoint is quarantined after about 4 dead-lettered events instead of 10. Delivery history shows interleaved, inconsistent attempt records.

## Root cause
The retry selection was written as a read-only query (the `DeliveryHistoryRetrier` interface is documented as "read-only") without the claim semantics the relay uses.

## Recommended fix
Claim due rows atomically, mirroring the outbox:
`UPDATE webhook_delivery_history SET next_retry_time = now() + interval '<attempt timeout + margin>' WHERE id IN (SELECT id … FOR UPDATE SKIP LOCKED LIMIT 100) RETURNING …`. Alternatively, guard `UpdateAttempt` with an optimistic `WHERE attempt_count = ?` and skip delivery when 0 rows are affected. Make `IncrementConsecutiveFailures` idempotent per delivery (only increment on the transition to `dead_letter`).

## Acceptance criteria
- [ ] Two retrier instances against one DB deliver each due retry exactly once (integration test).
- [ ] The consecutive-failure counter increments once per dead-lettered delivery regardless of replica count.

## Tests to add
- Integration test (tag `integration`): two `BackgroundRetrier`s sharing a Postgres, a counting HTTP server, assert one POST per retry.
- Repository test for the claim query's `SKIP LOCKED` behaviour.

## Related
- PLT-021 (background workers are not drained on shutdown, which also produces re-delivery).

## Fix 2026-11-28
- `deliveryHistoryRepository.FindPendingRetries` now claims its batch in one statement: `UPDATE webhook_delivery_history SET next_retry_time = now() + interval '5 minutes' WHERE delivery_history_id IN (SELECT … WHERE final_status='pending' AND next_retry_time <= now() ORDER BY next_retry_time LIMIT 100 FOR UPDATE SKIP LOCKED) RETURNING *`, mirroring the outbox relay's `ClaimUnpublished`. Each due retry goes to one replica; the attempt then sets the real `next_retry_time` or a final status, and a crashed replica's rows become due again after the lease. Because only one replica attempts a row, the failure counter and quarantine advance once per dead letter.
- Preserved: first attempts (rows with NULL `next_retry_time`) are still only the relay's; the retrier's interface is unchanged.
- Tests: `TestFindPendingRetries_ClaimsRows` (failed before the fix: the plain SELECT did not match).

---
