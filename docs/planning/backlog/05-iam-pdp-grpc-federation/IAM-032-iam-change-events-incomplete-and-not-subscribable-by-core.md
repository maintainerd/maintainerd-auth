# IAM-032: Core cannot subscribe to IAM change events over its contract, and attaching or detaching a role policy emits no event at all

| Field | Value |
|---|---|
| Status | ⬜ Todo |
| Type | Missing feature |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/iam/service_role_policy.go`, `internal/webhook/routes.go`, `internal/event/constants.go` |
| Standard | CloudEvents 1.0; AWS EventBridge IAM events (pattern) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Services that cache policy bundles or decisions refresh on IAM events (`iam.policy.updated`, `iam.service.policy.assigned`, `iam.service.policy.removed`). Two gaps:
- Webhook endpoints are managed only through the REST console API. Core, which owns platform wiring, cannot register the platform's endpoint through its contract.
- Attaching or detaching a policy on a role writes an auth-event log line only. User-principal decision caches (IAM-008) are never told.

## Evidence
- Role policy attach/detach logs an auth event (`internal/iam/service_role_policy.go:97-105`) and emits no integration event. Compare `service.policy.assigned` emitted at `internal/iam/service_service.go:615`.
- Webhooks are REST/console-only (`internal/server/grpc_permissions.go:20-26`; `seeder/013_control_actions.go:26-33`).

## Impact / failure scenario
After an operator attaches a deny policy to a role, platform services keep allowing until their bundle cache expires.

## Root cause
Push invalidation was built for service policies only.

## Recommended fix
- Emit `iam.role.policy.attached` and `iam.role.policy.detached` from the same transaction, and add them to the event catalog.
- Give core a narrow gRPC `WebhookService` (create, list, delete endpoint for the root tenant), gated by `webhook-endpoint:*` and **not** in the default control actions; core asks for it by name. Or decide that the platform consumes events through the outbox and RabbitMQ (`RABBITMQ_URL`) instead, and document that in `docs/integration/core.md` §6.

## Acceptance criteria
- [ ] Attaching a policy to a role emits an event that a subscribed endpoint receives.
- [ ] Core has a documented, contract-level way to receive IAM events.

## Tests to add
- `internal/iam/service_role_policy_test.go` asserts the event; a webhook delivery integration test.

## Related
IAM-008, IAM-031, ECO-041. Contract: `docs/integration/core.md` §6.
