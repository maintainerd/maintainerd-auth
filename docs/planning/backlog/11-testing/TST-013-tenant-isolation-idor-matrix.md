# TST-013: Tenant isolation / IDOR is not proven for every tenant-owned resource (several packages have zero cross-tenant tests)

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap · Test harness |
| Severity | High |
| Tier | Integration · Unit |
| Component | Every tenant-owned resource: users, roles, permissions, policies, APIs, services, clients (+ URIs, secrets, roles), IdPs, federations, webhooks, invites, auth events, audit log, branding, email/SMS config and templates, security settings, IP rules, sessions, consents, signing keys, registration flows, dashboard |

## Summary
In a multi-tenant IAM, one missing `tenant_id` predicate is a full cross-tenant breach. Isolation is enforced in three places, and each must be tested:
- the handler (tenant from the auth context);
- the service (`…AndTenantID` lookups);
- the repository SQL.

Some packages have strong cross-tenant tests: oauth, iam, client, tenant, user and idp. Others have none. Many handler mocks ignore the `tenantID` argument, so a handler that passed the wrong tenant would not be caught. The only "integration" isolation test checks with a regex that the SQL text contains `tenant_id`.

## Current state
- Grep count of cross-tenant phrases in tests ("another tenant", "cross-tenant", "tenant mismatch", "belong", …): authn 16, client 28, iam 38, idp 28, oauth 31, tenant 22, user 24, **webhook 0, invite 0, authevent 0, notifier 0, event 0, dashboard 0**, branding 1, mfa 1, auditlog 1, setup 1, secpolicy 5, federation 4.
- `invite/handler_test_helpers_test.go:32-58`: the mock receives `tenantID` and the tests never assert it. `TestInviteHandler_Send_Success` (`handler_invite_test.go:63-76`) is status-only.
- `webhook/repository_endpoint.go:81-83` scopes by tenant, but no webhook test asserts that the handler passes the caller's tenant, or that a foreign UUID returns 404.
- `tests/integration/tenant_isolation_test.go:35-92`: 3 finders, sqlmock regex `WHERE.*tenant_id.*LIMIT`. It would pass with `tenant_id = 0 OR 1=1`.
- `tests/e2e/multi_tenant_test.go`: stub handlers; it only asserts 401 without a JWT.
- `iam/repository_role.FindByUUIDAndTenantID` and `iam/repository_permission.FindByUUIDsAndTenantID` are 0 %.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Integration, generated matrix: for every internal-API resource route (from the TST-008 golden table), seed resource R in tenant B; an admin of tenant A with **all** permissions calls GET, PUT, PATCH and DELETE on `/…/{R.uuid}` | 404 (not 403, so no existence oracle); B's row is unchanged (re-read from DB); the body contains none of B's fields | ⬜ Todo |
| 2 | List endpoints for every resource, with tenants A and B both seeded | A's list contains only A's rows; `total` counts only A | ⬜ Todo |
| 3 | Create with a foreign reference: tenant A creates a role binding to B's permission UUID, a client referencing B's IdP, a service-policy attachment with B's policy, or an invite with B's registration flow | 404/400; no row created | ⬜ Todo |
| 4 | gRPC: a service principal of tenant A calls each tenant-scoped RPC with B's UUIDs (incl. `on_behalf_of` of a B user, exists: `grpc_onbehalfof_test.go:108`) | `NotFound`/`PermissionDenied` | 🟨 Partial |
| 5 | Public surface: `client_id` of tenant A with `tenant_id` or `Host` of tenant B (`resolveClient` priority, `CLAUDE.md` "Auth surface contract") | rejected; never resolves B's client | ⬜ Todo |
| 6 | Subdomain host spoofing: `Host: b.identity…` with A's client cookie or JWT | rejected or treated as tenant B without A's session | ⬜ Todo |
| 7 | Unit, per handler: the mocks **assert** the `tenantID` they receive equals the auth-context tenant (webhook, invite, authevent, notifier, auditlog, branding, mfa admin, dashboard) | `assert.Equal(t, testTenantID, gotTenantID)` | ⬜ Todo |
| 8 | Unit, per service: a `FindByUUIDAndTenantID` miss → `NotFound`, and the service never falls back to `FindByUUID` | for every service that has both | ⬜ Todo |
| 9 | Cache isolation: the user-context cache key for user U in tenant A is never served for tenant B (same `sub`, different `client_id`) | real Redis | ⬜ Todo |
| 10 | Signing keys / JWKS per tenant (if per-tenant keys exist): tenant A's JWT is not valid at tenant B's issuer | rejected | ⬜ Todo |
| 11 | Webhook delivery: an event from tenant A is never delivered to B's endpoints (outbox relay) | — | ⬜ Todo |
| 12 | Audit log and auth events: tenant A's admin cannot read B's entries via filters (`?tenant_id=B` ignored or refused) | — | ⬜ Todo |

## Harness / tooling needed
- TST-011 harness with a two-tenant fixture (`SeedTenantPair`), plus the TST-008 golden route table to generate case 1 automatically. Any new route then gets an isolation test by default.

## Done when
- [ ] The generated cross-tenant matrix covers 100 % of `{uuid}` routes on the internal and management routers
- [ ] Every handler test helper asserts the tenant argument
- [ ] `tests/integration/tenant_isolation_test.go` (sqlmock) is replaced

## Related
SECURITY-TEST-MATRIX row 24; TST-008, TST-011, TST-014.

## Re-audit 2026-11-28
Measured with guard deletion (`go test -overlay`, owning package). No test fails when these tenant guards are disabled:
- `internal/oauth/service_token.go:910` introspection: caller in another tenant may introspect (`tokenClient.TenantID == caller.TenantID` removed).
- `internal/webhook/handler_subscription.go:128` `AddSubscription`: event type from another tenant.
- `internal/server/adapters_middleware.go:137` `toAuthUser`: roles from other tenants are no longer filtered out of the request's auth user.
Killed (tested): `iam/service_role.go:205`, `:958`, `iam/service_api.go:155`, `iam/grpc_helpers.go:215`, `client/repository_client.go:90` (tenant predicate dropped).
Integration compile check re-run today: `cache` and `repository` still fail to build (same errors as TST-011).

## Fix 2026-11-28 (guard tests only)
The three tenant guards this ticket owns in the re-audit table now each fail a test when deleted (measured with `go test -overlay`):
- M19: `oauth` `TestIntrospect_TokenOfAnotherTenantsClientIsInactive`. The older "JWT issued to a client in another tenant" subtest used a foreign `iss` and an unresolvable client, so it never reached `callerMayIntrospect`'s tenant comparison.
- M41 (add and remove): `webhook` `TestSubscriptionHandler_ForeignTenantEventTypeIsNotFound`.
- M44: `server` `TestToAuthUser_KeepsOnlyTheRequestTenantsRoles`.

Status unchanged. The IDOR matrix across all resources is still open.

## Fix 2026-11-28
- The sqlmock regex isolation test (`tests/integration/tenant_isolation_test.go`) is replaced.
- `TestTenantFK_CrossTenantReferencesRejected` (real Postgres): `user_roles`, `role_permissions`, `client_roles` and `client_apis` rows pointing across tenants get a foreign-key violation, and so does `ClientRepository.Create` binding a client to another tenant's service. Same-tenant controls pass.
- `TestTenantScopedFinders_DoNotCrossTenants`: `client.FindByUUIDAndTenantID` and `iam.Role FindByUUIDAndTenantID` (previously 0 %) resolve in their own tenant and not in another.

Left open: the generated cross-tenant route matrix (case 1, needs TST-008's golden table), cases 2–12.

## Fix 2026-11-28 (sweep 3)
The TST-008 golden route table now exists (`internal/server/testdata/route_authz.golden`), which is the input the generated cross-tenant matrix (case 1) needs. Not built yet: seeding a second tenant with its own admin through the API is the missing piece (the setup wizard bootstraps only the system tenant).

Left open: cases 1–12.

## Fix 2026-12-03
Tests only. Cases 1–2 (and TST-014 case 12): `tests/integration/tenant_isolation_matrix_test.go` `TestTenantIsolation_GeneratedMatrix`. Two regular tenants are created through the API; tenant A's owner signs in to A's own console and steps up. Every internal route with a `{…_uuid}` in the golden route table (TST-008) is called with tenant B's resource id and with an id that exists nowhere; the table behind each id is found from `information_schema`, so new routes and resources join by themselves. Asserted: never a 2xx, B's answer equals the missing-id answer (and does not echo B's id), and B's rows still exist afterwards. This run: 106 route calls over 12 resource types in B; 46 list endpoints of A contain none of B's ids (A's own audit and auth-event logs excluded: they record the ids A typed).

**Real bugs found (not fixed), pinned in `knownOracles` (each subtest asserts no 2xx, then skips with "BUG: existence oracle"):** these routes answer another tenant's id differently from a missing one, which tells tenant A that B's resource exists (nothing is read or changed): `DELETE /branding/{uuid}` ("system branding cannot be deleted": the is_system check runs before the tenant scope), `GET /clients/{uuid}/roles` ("client does not belong to your tenant"), `PUT /users/{uuid}/force-password-change` ("user does not belong to your tenant"), and `PUT /tenants/{uuid}`, `PUT /tenants/{uuid}/status`, `GET|POST /tenants/{uuid}/members/`, `DELETE /tenants/{uuid}/members/{member_uuid}`, `PATCH …/{member_uuid}/role` (403 "You do not have access to … this tenant"). Fix: resolve through the tenant-scoped lookup first and answer 404 like a missing row; remove each entry when fixed so the matrix enforces it.

Plan for the rest: case 3 (create with a foreign reference: role binding to B's permission, client with B's IdP, policy attach, invite with B's flow → 404/400 and no row), 4 (gRPC with B's UUIDs through `internal/server/grpctest`), 5–6 (public surface: A's `client_id` with B's host), 7–8 (unit: mocks assert the received tenant; a `FindByUUIDAndTenantID` miss never falls back), 9 (user-context cache keys per tenant on real Redis), 10 (n/a while signing keys are deployment-wide), 11 (webhook outbox per tenant), 12 (audit/auth-event `?tenant_id=` of B ignored).

## Fix 2026-12-04
Commit `fix(tenancy): answer a foreign id exactly like a missing one`. The nine existence oracles pinned in the matrix's `knownOracles` are fixed and the skip list is removed, so the generated matrix now enforces every route:
- `middleware.AuthorizeCrossTenant`: a non-root caller naming another tenant gets `NotFound("tenant not found")`, the same error `tenantService.GetByUUID` returns for a missing tenant (was 403). Covers `PUT /tenants/{id}`, `/status`, and the four member routes; on gRPC the tenant boundary answers `NotFound` instead of `PermissionDenied`. Root callers keep their 403s (PDP deny, missing permission, step-up).
- `DELETE /branding/{id}`: tenant scope before the is_system check.
- `GET /clients/{id}/roles`, `PUT /users/{id}/force-password-change`: 404 instead of 403.
- Tests: `TestAuthorizeCrossTenant/a_regular_tenant_naming_another_tenant_gets_not_found`, `TestBrandingService_Delete_ForeignLooksMissing`, `TestClientService_ClientRoleGrants/listing_a_cross-tenant_client's_roles_answers_like_a_missing_client`, `TestUserService_ForcePasswordChange/wrong_tenant_answers_like_a_missing_user` (all fail without the fix); gRPC boundary tests in `internal/tenant`, `internal/iam`, `internal/server` now expect `NotFound`; `TestTenantIsolation_GeneratedMatrix` passes with no skips.

## Fix 2026-12-04
Cases added:
- Case 3: `tests/integration/tenant_isolation_refs_test.go` `TestTenantIsolation_ForeignReferencesOnCreate`. Tenant A's owner names a tenant-B resource in 12 create/bind requests (role→B permission, role→B policy, service→B policy, user→B role, client→B role, client→B API, client→B IdP, registration flow→B role, invite with B's registration flow, permission under B's API, client on B's IdP, API under B's service). Asserted: not 2xx, same status as an id that exists nowhere, no "belong" wording, the link/target table row count unchanged; where possible a control with A's own resource succeeds (so the refusal is the tenant check, not validation).
- Cases 5–6: `TestTenantIsolation_PublicSurfaceAndHostSpoofing`. Public login with A's client_id plus tenant_id = B's slug or UUID → 400, no token. `/oauth/authorize` with A's session: A's client on A's host proceeds (control); A's client on B's subdomain only bounces to A's own host (no code, no consent, B's host absent); B's client driven by A's session (on B's host and with no tenant host) → invalid_request, no code.
- Case 7: handler tests assert the service receives the auth-context tenant (7331, not the fixture constant) on every tenant-scoped handler: `webhook` `TestWebhookEndpointHandler_PassesTheCallersTenant`, `invite` `TestInviteHandler_PassesTheCallersTenant` (mock gained `getByUUIDFn`), `authevent` `TestAuthEventHandler_PassesTheCallersTenant`, `notifier` `TestConfigHandlers_PassTheCallersTenant`, `branding` `TestBrandingHandlers_PassTheCallersTenant` (branding, email and SMS templates), `dashboard` `TestHandler_GetSummary_CountsTheCallersTenant`, `mfa` admin reset mocks now receive and assert `tenantID` (was dropped by the mock). `auditlog` already asserted it.
- Case 8: `webhook` `TestWebhookEndpointService_ScopedMissIsNotFound`, `invite` `TestInviteService_ScopedMissIsNotFound`: a scoped miss → NotFound on every by-id operation, no unscoped `FindByUUID` (a trap repo returns a foreign row / panics), no write.
- Case 9: `tests/integration/cache/user_context_tenant_test.go` `TestIntegration_UserContext_TenantIsolation` (real Redis): same sub, A's client entry never served for B's client, distinct keys, invalidating A leaves B's entry.
- Case 10: n/a — signing keys are deployment-wide (one issuer), there is no per-tenant JWKS to cross.
- Case 11: `TestTenantIsolation_WebhookOutboxStaysInTenant`: an outbox event of A, relayed by the real relay worker, produces exactly one delivery row (A's endpoint); B's subscribe-all endpoint gets none.
- Case 12: `TestTenantIsolation_LogsIgnoreAQueryTenant` (integration: `management-audit-log`, `auth-events`, `auth-events/export` with `tenant_id`=B's UUID/id/slug return none of B's rows) plus unit `TestManagementAuditLogHandler_List_IgnoresAQueryTenant` and the authevent/dashboard tests above.

**Bugs found and fixed** (commit `fix(tenancy): another tenant's identity provider or role answers like a missing one`; the integration test failed before with 403 vs 404):
- `internal/client/service_client_connection.go:92` (connect B's IdP to A's client) and `internal/client/service_client.go:706` (create a client on B's IdP): 403 "identity provider does not belong to tenant" → 404 "identity provider not found".
- `internal/idp/service_registration_flow.go:253` (grant B's role to A's registration flow): 403 → 404 "role not found: <id>".
- Unit tests: `TestClientService_AddConnection/identity_provider_tenant_mismatch` (now asserts the exact missing-id error), `TestClientService_Create/identity_provider_of_another_tenant_answers_like_a_missing_one`, two registration-flow subtests now expect NotFound.

**New finding (not fixed, message-wording oracle):** several routes return the same status for a foreign and a missing id but different text, e.g. `POST /users/{id}/roles` ("role not found not found" vs "role not found or access denied"), `POST /clients/{id}/apis` ("API not found: <id>" vs "API not found or access denied: <id>"), `POST /apis/` ("service not found not found" vs "service not found or access denied"). 132 "or access denied" sites; normalising them is a cross-cutting change, so the test asserts the status contract only. Also `apperror.NewNotFound("role not found")` renders "role not found not found".

Left open: case 4 (gRPC RPCs with B's UUIDs through `internal/server/grpctest`), case 8 for the remaining services (most use `FindByUUID` + tenant compare, whose result the generated matrix covers end to end).

**Tests:** unit `go test -p 1 ./internal/{webhook,invite,authevent,auditlog,branding,notifier,mfa,dashboard,client,idp}`; integration `-tags integration -run 'TestTenantIsolation_ForeignReferencesOnCreate|TestTenantIsolation_PublicSurfaceAndHostSpoofing|TestTenantIsolation_WebhookOutboxStaysInTenant|TestTenantIsolation_LogsIgnoreAQueryTenant' ./tests/integration/` and `-run TestIntegration_UserContext_TenantIsolation ./tests/integration/cache/`.

**DB:** none

## Fix 2026-12-05
- Case 4: `tests/integration/grpc_tenant_matrix_test.go` `TestTenantIsolation_GRPCMatrix`. New integration/e2e-only seam `server.NewTestGRPCServer` (beside `NewTestRouters`) serves the production gRPC surface and interceptor chain without TLS; `tests/integration/grpc_harness_test.go` serves it over bufconn as the system IAM instance with the control plane on (restored on cleanup). Tenant A's first service gets, through the REST API, a policy allowing every permission of A on `/maintainerd.auth.v1.*` and A's permission MRNs. Every unary RPC of Tenant, TenantSetting, Service, API, Permission, Policy, Role, Client, User, UserProfile and WorkloadIdentityFederation whose request names an id besides `tenant_id` is built from the proto descriptors (new RPCs join by themselves) with `tenant_id` = A and every other id/ids field = a live tenant-B resource of that kind (found through `information_schema`), and again with ids that exist nowhere. RPCs that act only for a human are retried with A's owner as the delegating actor (`act` claim). Result this run: 79 RPCs, 52 NotFound, 24 InvalidArgument (validation before any lookup, identical for missing ids), 1 Unimplemented (`GetClientSecret`), 2 OK (List filters naming B's id, which answer byte-for-byte like an unknown id). Asserted: B's ids answer with the same code as missing ids, never a success except such a filter, B's ids never echoed in the message or body, and a digest of every tenant-B row in every `tenant_id` table unchanged.
- Case 8: covered end to end. Every by-id REST route (`TestTenantIsolation_GeneratedMatrix`) and now every by-id gRPC RPC answers another tenant's id exactly like a missing one through the real services and repositories, which is what a fallback to an unscoped `FindByUUID` would break. Per-service unit pins remain for webhook and invite (`…_ScopedMissIsNotFound`).

No bugs found.

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run 'TestTenantIsolation_GRPCMatrix' ./tests/integration/`

**DB:** none
