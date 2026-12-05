# MTN-008: A tenant's owner cannot delete their own tenant, and deleting a tenant leaves its users active and their sessions unrevoked until the 30-day purge

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Requirement |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/tenant/service_tenant.go` (`DeleteByUUID`), `handler_tenant.go` (`Delete`), `handler_tenant_grpc.go` (`DeleteTenant`), `internal/tenant/repository_tenant.go`, `internal/app/services.go` (`tenantCascadeModels`), `internal/setup/seeder/004_permission.go` |
| Standard | MTN-001 item 4 and its acceptance criterion 3, GDPR Art. 17 (erasure on account closure), Keycloak realm delete |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
MTN-001 says every regular tenant is deletable by a caller with the tenant-delete permission: the tenant's owner, or root IT holding it. Today:
- **Only root IT can delete.** `tenant:delete` is a system-only permission, never seeded into a regular tenant. The REST handler refuses a non-root token, and the service requires a root `tenant_members` row.
- **Deletion is incomplete until the purge.** It soft-deletes an explicit list of models, but not `users`, `user_sessions`, `user_roles`, profiles or MFA factors. It does not revoke sessions (unlike `SetStatus`). Users stay `active` for the retention period. Current access is blocked only indirectly: every client is soft-deleted, so `FindBySubAndClientID` misses.
- **`tenant.deleted` is emitted after the tenant's webhook endpoints are cascaded away**, so it reaches no one (see also MTN-013).

## Evidence
- System-only permission: `internal/setup/seeder/004_permission.go:16-18` (`"tenant:create"`, `"tenant:delete"`).
- REST: `handler_tenant.go:619-622` ("Only members of the system tenant can delete tenants").
- Service: `service_tenant.go:476-484` (root membership row required).
- Cascade list without `users`/`user_sessions`/`user_roles`/MFA: `internal/app/services.go:559-599`. `DeleteByUUID` (`service_tenant.go:489-495`) calls `DeleteTenantCascade` and the soft delete, but not `revokeTenantSessions` (`repository_tenant.go:158`), which `SetStatusByUUID` does call (`service_tenant.go:419-423`).
- Event after cascade: `service_tenant.go:497-505` emits after `DeleteTenantCascade` deleted `webhook.WebhookEndpoint` (`services.go:569`).
- Purge is complete at the DB level (FK `ON DELETE CASCADE`, DAT-006, `retention.go:54-88`).

## Impact
- A customer cannot close its own tenant. It must ask the platform, which breaks the self-service model Cognito and Keycloak offer.
- For 30 days after a deletion, the tenant's user rows are `active` with unrevoked sessions. Any path that resolves a user without a live client, now or in future (for example a root-IT cross-tenant read under MTN-004, or a gRPC principal lookup), sees live accounts. Erasure requests during that window are ambiguous.

## Root cause
Deletion was made root-only before owners existed (TEN-003), and the delete path never reused the status path's revocation.

## Recommended fix
1. **Permission.**
   - Seed `tenant:delete` into regular tenants' `super-admin` (remove it from `systemOnlyPermissions`). Keep `tenant:create` root-only.
   - In `DeleteByUUID`, authorize **either** the target tenant's **owner** (`IsTenantOwner`), with the request coming from the tenant's own credential, **or** root IT through R2 (MTN-004; until then, the existing root-membership check).
   - REST and gRPC: drop the "root token only" handler checks in favour of the service rule. Keep step-up (already on both).
   - Require a typed confirmation (`"confirm_name": "<slug>"`) in the body, like Keycloak and GitHub.
2. **Completeness, in the delete transaction:**
   - Run `revokeTenantSessions`.
   - Set `users.status = 'inactive'` for the tenant.
   - Deny-list the tenant's outstanding access JTIs, or rely on MTN-003's post-auth state check (deleted ⇒ refused).
   - Emit `tenant.deleted` **before** the cascade, and to the root tenant (MTN-013).
   - Invalidate the tenant's user-context cache (already done, DAT-009).
3. Keep the soft-delete + 30-day purge. Add an explicit root-IT "purge now" for erasure requests (optional).

Preserves: root-tenant undeletability (`service_tenant.go:468-470`, handler `:631-634`), step-up, actor-tenant audit, and the retention purge and its GUCs (DAT-006).

**Order:** after MTN-004 (R2) and MTN-013 (audit/events). Same files as MTN-007, so run them in sequence.

## Acceptance criteria
- [ ] The owner of a regular tenant can delete it with step-up and a typed confirmation. A non-owner member holding `tenant:delete` cannot. Root IT with the permission and grant can.
- [ ] After deletion, every user of the tenant is `inactive` and every session and refresh grant is revoked, in the same transaction.
- [ ] A webhook subscribed to `tenant.deleted` in the root tenant receives it.
- [ ] The root tenant is still refused on REST and gRPC.

## Tests to add
- `service_tenant_test.go`: owner delete succeeds; member delete → 403; root tenant → validation error.
- Real Postgres: delete → `users.status` all inactive, `user_sessions.revoked_at` set, then purge → rows gone.
- Seeder test: `tenant:delete` is present in a regular tenant's `super-admin` and `tenant:create` is not.

## Related
DAT-006, TEN-010, MTN-001 item 4, MTN-003, MTN-004, MTN-013, MTN-018.

## Fix 2026-12-03
**Who deletes.** One rule, `authorizeTenantDelete` (`service_member.go`), used by REST `Delete` and gRPC `DeleteTenant`: on its own tenant the caller must be the tenant's **owner** (`IsTenantOwner`); on another tenant the caller goes through `middleware.AuthorizeCrossTenant` with `tenant:delete` (root IT, PDP grant, step-up). A member holding `tenant:delete` gets 403. The tenant's name must be typed again: REST body `{"confirm_name": "<slug>"}`, gRPC `DeleteTenantRequest.confirm_name` (new proto field 3); a mismatch is 400 and nothing is deleted. The root tenant is still refused by the service (`refuseSystemTenantChange`, 400 on both transports). `tenant:delete` is removed from `systemOnlyPermissions`, so regular tenants' `super-admin` (the owner) holds it; `tenant:create` stays root-only. The control-plane lock (`refuseWhenControlled`) still applies.

**Completeness.** In the delete transaction, before the cascade: `deactivateTenantUsers` sets every user of the tenant `inactive` and runs `revokeTenantSessions` (sessions and refresh tokens). `tenant.deleted` is emitted before the cascade and to the root (MTN-013). Soft delete + 30-day purge unchanged. No "purge now".

**Tests (fail without the fix):** `TestTenantHandler_Delete` (owner deletes, member 403, wrong confirmation 400, missing body 400, root IT 200), `TestTenantGRPCHandler_TenantRPCs` (owner/member/confirmation on gRPC), `TestTenantService_DeleteByUUID/success` (expects the three deactivation statements; failed with the call removed via `-overlay`), `TestTenantDeleteReachesRegularTenants` (seeder).

**API change:** `DELETE /tenants/{tenant_uuid}` now requires the JSON body `confirm_name` (docs/openapi.yaml; added the missing `Forbidden` response component). The console must send it.

**DB:** none (re-run setup seeding to add `tenant:delete` to existing regular tenants).
