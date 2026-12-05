# MTN-013: Root-IT actions on a tenant are audited in only one tenant (the target on REST, the root on gRPC), the target sees a blank actor, and tenant lifecycle events never reach the root tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/handler_tenant.go`, `handler_member.go`, `handler_setting.go`, `internal/auditlog` (`Record`, `Backstop`, repository join), `internal/server/grpc_audit_interceptor.go`, `internal/tenant/service_tenant.go` and `service_member.go` (event emission) |
| Standard | NIST SP 800-53 AU-2/AU-3/AU-9, PCI DSS 10.2.2 (all actions by administrators logged), Keycloak admin events (stored with the admin's realm in `authDetails`) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
- **REST:** when root IT updates, suspends, or edits members of tenant B, the audit row is written **only to B's** `management_audit_log`. That marks the trail written, so `Backstop` skips the root-tenant row, and the root tenant has no record of its own operator's action.
- **Inconsistent within REST:** `tenant.create` and `tenant.delete` go to the actor's (root) log instead.
- **gRPC:** the audit interceptor uses the caller's claim tenant, so gRPC actions land **only in the root**.
- **Unreadable actor in B:** the audit list joins the actor on `users.tenant_id = log.tenant_id`, so B's admins see a root operator's action with a blank actor.
- **Events:** `tenant.created` is emitted under the new tenant (no endpoints yet). `tenant.deleted` is emitted after the tenant's webhook endpoints are cascaded away. Update, status and member events go only to the target. The root tenant, which runs the platform, never gets tenant lifecycle events.

## Evidence
- Target-only: `handler_tenant.go:539` (`tenant.update`), `:595` (`tenant.set_status`). `handler_member.go:95,140,172` (`tenant_member.*`). All call `logAudit(r, tenant.TenantID, …)`.
- Actor-only: `handler_tenant.go:481` (`tenant.create`, `tenantID = auth.Tenant.TenantID`) and `:653` (`tenant.delete`, `actorTenantID`).
- Backstop skips a written trail: `internal/auditlog/backstop.go:20-36`.
- gRPC: `internal/server/grpc_audit_interceptor.go:50,80` (`tenantID = claims.TenantID`).
- Actor join: `internal/auditlog/repository_management_audit_log.go:45-50` (`AND users.tenant_id = management_audit_log.tenant_id`).
- Events: `service_tenant.go:256-262` (`tenant.created` under the new id), `:497-505` (`tenant.deleted` after `DeleteTenantCascade` removed `webhook.WebhookEndpoint`). Delivery is keyed on `outbox.TenantID` (`internal/app/webhook_delivery.go:55`).

## Impact
- Root IT cannot answer "what did our operators do to customer tenants" from its own log when the action was on REST. Customers cannot see who did it.
- A tenant admin with `tenant-setting:update` can shorten the tenant's audit retention, or disable the trail (TEN-008 step-up applies), and remove the only record of a root operator's action on that tenant.
- Platform automation (billing, provisioning in core) cannot subscribe to tenant lifecycle events from the root tenant.

## Root cause
Each handler chooses one tenant for its audit row. The audit model has no "actor tenant" separate from "resource tenant".

## Recommended fix
1. Add `actor_tenant_id` to `management_audit_log`. A nullable column, which DAT-001 lists `actor_*` as allowed to be cross-tenant.
2. Add one helper `auditlog.RecordCrossTenant(r, actorTenant, targetTenant, …)` that writes the row to the **target** tenant (with `actor_tenant_id = root`) and a twin row to the **actor's** tenant when they differ. Use it from every tenant-management handler and the gRPC audit interceptor. MTN-004's authorizer can call it so no handler forgets.
3. Resolve the actor's display name by `actor_tenant_id`, not the row's tenant.
4. Events:
   - Emit `tenant.created`, `tenant.updated`, `tenant.status_changed`, `tenant.deleted`, `tenant_member.*` and `tenant.ownership_transferred` (or `_reassigned`, MTN-007) **also to the root tenant**.
   - Emit `tenant.deleted` **before** `DeleteTenantCascade`.
   - Register these as root-only event types (regular tenants keep receiving their own).
5. Retention: root-IT rows in the target tenant are not affected by the target's `audit_config` purge. Alternatively, rely on the root twin, which follows the root's retention.

Preserves: tenant-scoped audit reads (a tenant still sees only its own rows), existing actions and names, the Backstop floor, and the tenant's own events.

## Acceptance criteria
- [ ] A REST root-IT `tenant.update`/`set_status`/`tenant_member.*` on tenant B creates a row in B (actor name visible) and a row in the root tenant.
- [ ] A gRPC root-IT action does the same.
- [ ] A root webhook subscribed to `tenant.deleted` receives it.
- [ ] Tenant B cannot read the root tenant's twin rows.

## Tests to add
- Handler tests for every tenant-management route: both rows exist, with the right `tenant_id`/`actor_tenant_id`.
- Real Postgres: B's audit list shows the root actor's name.
- Event test: `tenant.deleted` outbox row exists for the root tenant and is delivered.

## Related
TEN-008, PLT-013 (Backstop), DAT-001 (actor columns allowlisted), MTN-004, MTN-007, MTN-008.

## Fix 2026-12-03
**Audit.** `management_audit_log` gets `actor_tenant_id` (nullable, no FK: the actor's tenant is the root, never purged). `auditlog.LogEntry.ActorTenantID` defaults to the request scope's `ActorTenant`. When it differs from the row's tenant, the logger writes the row to the target tenant (with `actor_tenant_id`) and a twin row to the actor's (root) tenant. So every caller of `Record`/`Log` gets both rows without remembering: the tenant and member REST handlers, the REST `Backstop` and the gRPC audit interceptor. `AuthorizeCrossTenant` records the granted target on the request's `AuditTrail` (`SetTarget`); the gRPC interceptor (now installs a trail) and the backstop log to that target. `tenant.create` and `tenant.delete` now log in the new/deleted tenant too (twin in root), the same shape as update. The audit list resolves the actor's user and client name by `COALESCE(actor_tenant_id, tenant_id)`, so tenant B sees the root operator's name. B still reads only its own rows (`TenantScopeOn` unchanged); the root twin is in the root. Retention: the root twin follows the root's retention (ticket option b).

**Events.** One helper, `emitTenantEvent`, writes each `tenant.*` and `tenant_member.*` event to the tenant and a copy to the root tenant (payload `{"tenant_uuid": …}`); an event about the root is written once. `tenant.deleted` is emitted before `DeleteTenantCascade`. The event types are unchanged (no new catalogue entries).

**Preserved:** tenant-scoped audit reads, action names, the Backstop floor, a tenant's own events.

**Tests (fail without the fix):** `TestRootITAction_AuditedInBothTenants` (failed with the twin disabled via `-overlay`), `TestManagementAuditLogger_CrossTenantTwin`, `TestBackstop_CrossTenantTarget`, `TestGRPCAuditInterceptor_CrossTenantLogsTheTarget`, `TestAuthorizeCrossTenant_NamesTheTargetOnTheAuditTrail`, `TestTenantEvents_ReachTheRootTenant` (root copy, delete emits before cascade, root once), repository SQL test asserts the `COALESCE` join.

**DB:** `ALTER TABLE management_audit_log ADD COLUMN actor_tenant_id BIGINT;`
