# IAM-032: Core cannot subscribe to IAM change events over its contract, and attaching or detaching a role policy emits no event at all

| Field | Value |
|---|---|
| Status | ✅ Done |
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
- [x] Attaching a policy to a role emits an event that a subscribed endpoint receives.
- [x] Core has a documented, contract-level way to receive IAM events.

## Tests to add
- `internal/iam/service_role_policy_test.go` asserts the event; a webhook delivery integration test.

## Related
IAM-008, IAM-031, ECO-041. Contract: `docs/integration/core.md` §6.

## Fix 2026-12-18

- **Decision: the broker, not a gRPC `WebhookService`.** Webhook endpoints are per tenant (`DeliverToWebhooks` reads `FindActiveByTenantID(outbox.TenantID)`), so an endpoint core registered in the root tenant would never see a customer tenant's role-policy change, which is the case the ticket is about. The platform instead consumes a **platform feed** on the existing broker, the AWS EventBridge pattern (every account's IAM changes on one bus). Core gains no RPC and no action: its control policy and the §12 contract are unchanged, so least privilege holds. Webhooks stay per tenant, human-managed, step-up gated.
- **New events.** `iam.role.policy.attached` and `iam.role.policy.detached` (`internal/event/constants.go`, catalog 43 → 45, seeded per tenant by `SeedEventTypes`). `changeRolePolicy` (`internal/iam/service_role_policy.go`) emits them inside the change's transaction, only when a link is actually created or removed; the subject is the role, the actor the operator, no policy content (thin event). A failed outbox write rolls the change and its audit row back.
- **Platform feed** (`internal/event/platform_feed.go`). On when `CONTROL_PLANE_ENABLED=true` and `RABBITMQ_URL` is set (`internal/app/services.go`); off, nothing changes for standalone. It carries every PDP input: `iam.policy.updated`, `policy.deleted`, `iam.service.policy.*`, `iam.role.policy.*`, `role.updated`, `role.deleted`, `role.permissions_changed`, `permission.updated`, `permission.deleted`, `api.status_changed`, `api.deleted`, `service.status_changed`, `service.deleted`, `user.role_*`, `user.status_changed`, `user.deleted`. For these types the write gate skips the tenant's listener check and switches (a tenant cannot mute the platform's invalidation; the operator's global `is_active` switch still applies), and the broker arm publishes without a per-tenant `event_route` (exchange `maintainerd-auth.events`, routing key = type, the public tenant UUID in the body).
- **Contract.** `docs/integration/core.md` §1 (`RABBITMQ_URL`) and §6 "IAM change events" (where, what, body, at-least-once semantics, the 30 s bundle expiry as backstop); the feed list is pinned to the page by `TestPlatformFeed_DocumentedInCoreContract`. ADR-0006's `CONTROL_PLANE_ENABLED` row, `environment-variables.md` and `docs/features/iam-authorization.md` updated. No route, RPC or migration changed.
- **Tests.** `TestRoleService_ChangeRolePolicy` (attach and detach emit exactly one event with role, tenant and actor; denied neighbours emit none: another tenant's role, a system role, a policy beyond the actor's authority, a missing policy; idempotent attach and detach emit none; an outbox failure rolls back), `TestWriteGate_PlatformFeed` (on: written for a tenant with no listener and a muted switch, with no per-tenant lookup; the global switch still stops it; an uncarried type keeps the tenant gate; off: the tenant gate holds), `TestBrokerDeliver_PlatformFeed` (on: published without a route; uncarried types still need a route; off: needs an enabled route; no broker publishes nothing; an unresolvable tenant is not published), `TestPlatformFeed_Carries`, and the real-Postgres `TestRolePolicyEvents_ReachSubscribedWebhook` (the subscribed endpoint gets one attached and one detached delivery; an endpoint subscribed to another type and another tenant's subscribe-all endpoint get none; a repeated attach writes no second event).
- **Left open.** The event-type catalog is seeded per tenant at setup and tenant creation only, so a database set up before this change has no `event_types` rows for the two new keys, and the write gate (global `is_active` lookup) writes neither event until they are seeded. Fresh installs are unaffected; before v0.2.0 there is no upgrade path to cover (migrations are create-only). In ecosystem mode a tenant's own subscribe-all webhook also receives feed types the tenant switched off (they are its own events).
