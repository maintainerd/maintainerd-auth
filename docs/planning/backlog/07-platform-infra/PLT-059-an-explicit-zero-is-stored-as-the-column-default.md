# PLT-059: An explicit 0 is stored as the column default: webhooks lose a retry, "no SMS limit" becomes 1,000

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (production-mode server behind nginx, K4 smoke test) |
| Mode | Both |
| Component | `internal/webhook`, `internal/notifier/model_sms_config.go`, `internal/event/service_event.go` |

## Summary
GORM leaves a zero value out of the `INSERT` when the field has a `default:` tag, and the database default wins.
- **Webhooks.** A new delivery started at attempt 1 instead of 0. The first request said `X-Maintainerd-Attempt: 2`, and an endpoint got one retry fewer than configured: with 1 retry it got none.
- **SMS.** The first save of an SMS configuration with a daily limit of 0 (no limit) stored 1,000.

Found on the same path: a delivery given up on did not count its last attempt, and `request_id` in every event was empty.

## Evidence
Requests that reached an endpoint that always answers 500:

| Retries configured | Before | After |
|---|---|---|
| 0 | 1 | 1 |
| 1 | 1 | 2 |

An endpoint with 2 retries got 3 requests after the fix.

## Acceptance criteria
- [x] An endpoint gets its configured number of retries, numbered from 1.
- [x] The delivery history counts the last attempt.
- [x] A daily SMS limit of 0 is stored as 0.
- [x] An event carries the id of the request that caused it.
- [x] CI refuses a new field with the same trap.

## Fix 2026-12-26
- The two tags are gone; the SMS default is set in Go.
- `TestModelsStoreTheirZeroValues` (architecture test) refuses a non-zero GORM default on an int or bool. The twelve fields it lists never receive a 0 or false on create.
- `TestExplicitZeroIsStored` (integration).
