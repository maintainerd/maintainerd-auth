# DAT-001: The schema lets a row in tenant B reference a user, client, role or IdP of tenant A (no tenant-consistent foreign keys), and two live write paths already do it

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security · Data integrity |
| Severity | Critical |
| Confidence | Confirmed (traced in code; DDL read in migrations 029/030 and the join-table migrations) |
| Mode | Both |
| Component | `internal/platform/database/migration/0{14,15,21,22,23,24,28,29,30,31,47,51,52,53,61,62,63,74,77,78,79}_*.go`; write paths in `internal/authn/service_login.go`, `internal/idp/service_federation.go`; read paths in `internal/user/repository_user.go`, `internal/user/service_user.go` |

## Summary
Every tenant-owned table carries `tenant_id`, but each foreign key is a single column (`user_id → users`, `role_id → roles`, `client_id → clients`, …). Nothing in the database forces the referenced row to belong to the same tenant. Join tables (`user_roles`, `role_permissions`, `client_roles`, …) have no `tenant_id` at all. Tenant isolation therefore rests entirely on each service method remembering a manual check. Two methods forget it today, so a tenant-A user can obtain a persistent `user_identities` row (and sessions/tokens) in tenant B.

## Evidence
`030_create_user_identities_table.go:10-19, 37-52`: `tenant_id` and `user_id` are independent FKs.
```sql
tenant_id             BIGINT NOT NULL,
user_id               BIGINT NOT NULL,
...
ADD CONSTRAINT fk_user_identities_user FOREIGN KEY (user_id) REFERENCES users(user_id) ON DELETE CASCADE;
ADD CONSTRAINT fk_user_identities_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(tenant_id) ON DELETE CASCADE;
```
`029_create_users_table.go:12-14`: `users` has no `UNIQUE (tenant_id, user_id)` a composite FK could target.

Write path 1, MFA completion (`authn/service_login.go`): the user comes from the challenge token by UUID only (`:1188`), the client from the request (`:1216`), with no `user.TenantID == client.TenantID` check; then `:1010-1015`:
```go
created, err := s.userIdentityRepo.Create(&UserIdentity{
    TenantID:           clientTenantID(client),   // tenant B
    UserID:             user.UserID,              // user of tenant A
    IdentityProviderID: *idpID,
```
The challenge token has no tenant/client claim (`platform/jwt/jwt.go:1004-1012`: only `sub`, `aud`, `iss`, `jti`, `typ`).

Write path 2, self-service link (`idp/service_federation.go:663` → `idp/repository_provider.go:127-130` `Where("identifier = ?", identifier)` with no tenant), then `:712-719` writes `UserID: userID, TenantID: idp.TenantID`.

Read side trusts the row: `user/repository_user.go:228` joins `clients.tenant_id = user_identities.tenant_id` but never `users.tenant_id`; `user/service_user.go:2300-2307` `userHasTenantAccess` grants tenant access from identities alone.

## Impact / failure scenario
Any active user of tenant A with an MFA factor finishes MFA against tenant B's client and receives a session, tokens and a durable identity in B, bypassing B's registration policy. A tenant-B admin can then attach B roles to that user, because the user-side check is identity-based. The same class of bug in any future join-table write (roles, permissions, connections) would silently corrupt cross-tenant data, and the DB cannot catch it.

## Recommended fix
1. Give every parent a tenant-scoped key: `ALTER … ADD CONSTRAINT uq_<t>_tenant_pk UNIQUE (tenant_id, <pk>)` (users, clients, roles, permissions, apis, services, identity_providers, registration_flows, branding, policies, event_types, webhook_endpoints). Edit each create migration in place (pre-release policy).
2. Replace single-column FKs on tenant-carrying children with composite FKs, e.g. `FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, user_id) ON DELETE CASCADE`. For nullable SET NULL columns use `ON DELETE SET NULL (client_id)` (PostgreSQL ≥ 15 column list) so `tenant_id` is not nulled.
3. Add `tenant_id NOT NULL` to join tables and make both sides composite: `user_roles(tenant_id, user_id, role_id)`, `role_permissions`, `client_roles`, `client_apis`, `client_permissions`, `registration_flow_roles`, `service_policies`, `webhook_endpoint_events`.
4. App fixes (owned by other areas): bind the MFA challenge to tenant + client and check `user.TenantID` (AUN-001); tenant-filter `LinkIdentity` (IDP-004); make `userHasTenantAccess` / `ValidateTenantAccess` compare `users.tenant_id`.

## Checklist
| # | Item (table / relationship → today's guard) | Status |
|---|---|---|
| 1 | `user_identities (tenant_id, user_id) → users` — UNGUARDED (MFA completion `service_login.go:1240`) | ⬜ Todo |
| 2 | `user_identities (tenant_id, identity_provider_id) → identity_providers` — UNGUARDED (`LinkIdentity` `service_federation.go:663`) | ⬜ Todo |
| 3 | `user_sessions (tenant_id, user_id / client_id / identity_provider_id)` — app-guarded, partial (MFA path writes cross-tenant) | ⬜ Todo |
| 4 | `oauth_authorization_codes`, `oauth_refresh_tokens`, `oauth_consent_grants`, `oauth_consent_challenges` `(tenant_id, user_id, client_id)` — app-guarded (authorize checks only the request host tenant) | ⬜ Todo |
| 5 | `user_roles (user_id, role_id)` — no tenant_id; role side guarded, user side identity-based | ⬜ Todo |
| 6 | `role_permissions`, `client_roles`, `client_apis`, `client_permissions`, `registration_flow_roles`, `service_policies` — no tenant_id; app-guarded | ⬜ Todo |
| 7 | `client_identity_providers (tenant_id, client_id, identity_provider_id)` — app-guarded; readers never re-check | ⬜ Todo |
| 8 | `clients.service_id`, `clients.branding_id`, `apis.service_id`, `permissions.api_id` — app-guarded | ⬜ Todo |
| 9 | `invites.client_id / registration_flow_id`, `registration_flows.client_id`, `workload_identity_federations.client_id` — app-guarded | ⬜ Todo |
| 10 | `webhook_endpoint_events.event_type_id`, `event_routes.event_type_id`, `tenant_event_types.event_type_id` (event_types are per tenant) — app-guarded | ⬜ Todo |
| 11 | `account_link_requests`, `oauth_broker_sessions`, `user_trusted_devices`, `user_consents`, `data_erasure_requests`, `webauthn_challenges`, `user_lockouts` `(tenant_id, user_id)` — app-guarded | ⬜ Todo |

## Tests to add
| # | Test | Tier (unit/integration/e2e) | Status |
|---|---|---|---|
| 1 | Insert `user_identities` with a user from another tenant → expect SQLSTATE 23503 | integration | ⬜ Todo |
| 2 | Same for `user_roles`, `role_permissions`, `client_roles`, `client_identity_providers`, `user_sessions` | integration | ⬜ Todo |
| 3 | CompleteMFALogin with a tenant-A challenge against a tenant-B client → 401, no identity row | integration | ⬜ Todo |
| 4 | LinkIdentity with another tenant's IdP identifier → 404, no identity row | integration | ⬜ Todo |

## Related
AUN-001 (MFA verify mints cross-tenant session), IDP-004 (raw link identity missing tenant check), TST-013 (tenant isolation IDOR matrix), DAT-020 (unscoped `BaseRepository.FindByUUID`).

## Fix 2026-11-28
Schema (create migrations edited in place):
- Parents get `UNIQUE (tenant_id, <pk>)` (`uq_<table>_tenant_pk`): branding, services, policies, apis, permissions, roles, identity_providers, clients, client_apis, users, registration_flows, security_settings, event_types, webhook_endpoints.
- Every ownership FK between two tenant-owned tables is now composite `(tenant_id, x_id) → parent(tenant_id, x_id)`: checklist items 1-4 and 7-11, plus policy_version_history, idp email domains / allowed audiences, client_uris, workload_identity_federations, invites, security_settings_audit, oauth_par_requests / device / ciba / broker / authorize / dpop, webhook_delivery_history (which also gives its tenant_id the FK it lacked, PLT-015). Nullable `SET NULL` columns use `ON DELETE SET NULL (col)` so tenant_id is kept (PostgreSQL 15+; dev runs 17).
- Join tables (`service_policies`, `role_permissions`, `client_apis`, `client_permissions`, `client_roles`, `user_roles`, `registration_flow_roles`, `webhook_endpoint_events`) get `tenant_id NOT NULL` and composite FKs on both sides. A `BEFORE INSERT` trigger (`fill_tenant_id_from_parent`, migration 009) copies the tenant from one parent, so no Go writer had to change (several live in packages other fixers own) and the other side's composite FK rejects a cross-tenant link. A missing parent still raises `foreign_key_violation` (23503), so the 400 mapping is unchanged. Go models were not changed: nothing reads the new column.

Deliberately left unconstrained (the test's allowlist names each): `created_by`/`updated_by` and other attribution columns (`invites.invited_by_user_id`, `data_erasure_requests.requested_by_*`, `oauth_token_revocations.revoked_by_*`), `management_audit_log.actor_*` (system-tenant operators manage other tenants), `auth_events.actor/target_user_id` and `oauth_token_exchanges.*_id` (append-only history, DAT-006), and `tenant_members.user_id` (super-admin membership may be cross-tenant by design; today's code always provisions an in-tenant copy).

Write paths: both are already closed in the tree. `LinkIdentity` checks `idp.TenantID != tenantID` (committed); the MFA path's `ensureUserIdentityForClient` rejects `user.TenantID != clientTenantID(client)` (AUN-001, in the authn fixer's uncommitted change). The schema is now the backstop for both. The read side (`ValidateTenantAccess`) is safe by construction: an identity's tenant now always equals its user's tenant.

Tests (real Postgres): `TestTenantOwnedReferencesIncludeTenantID` (catalog: every tenant-to-tenant FK carries tenant_id unless allowlisted; join tables have NOT NULL tenant_id; a clean migrate also proves every parent key exists) and `TestCrossTenantReferencesAreRejected` (same-tenant links work and the join row inherits its tenant; cross-tenant user_identities/user_roles/role_permissions/client_roles/client_apis/client_permissions/client_identity_providers/user_sessions/clients.service_id fail with 23503; deleting a service nulls `clients.service_id` and keeps tenant_id). Both failed before the change (50 FKs listed, `user_roles.tenant_id` missing). Seeding the system tenant and a new tenant through the real seeders still works. Real-DB checks are opt-in: `MIGCHECK_DSN=<throwaway db> go test ./internal/platform/runner/ ./internal/tenant/` (they skip without it, like the existing `TestMigrationsApplyToFreshDatabase`). Unit tests use sqlmock and cannot see a schema change.

Existing dev DB: recreate it.
