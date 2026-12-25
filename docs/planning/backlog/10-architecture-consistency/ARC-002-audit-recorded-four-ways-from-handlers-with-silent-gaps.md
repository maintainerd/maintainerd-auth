# ARC-002: Audit and security events are recorded four different ways, from handlers, through optional setters that silently no-op

| Field | Value |
|---|---|
| Status | ✅ Done (the audit row commits with the change it records in every audited service; the exceptions and their reasons are in Fix 2026-12-26) |
| Type | Security-relevant design · Consistency |
| Severity | High |
| Confidence | Confirmed |
| Component | `internal/{iam,client,tenant,idp,invite,user,federation}/handler_*.go`, `internal/server/handlers.go`, `internal/server/grpc_audit_interceptor.go`, `internal/secpolicy`, `internal/authevent`, `internal/platform/security` |

## Summary
"Something privileged happened" is recorded through four unrelated mechanisms:
1. The management audit log. REST writes it from **handlers**, gRPC from **one interceptor**.
2. A separate `security_settings_audit` table that only secpolicy uses.
3. `authevent` rows, which mfa admin MFA resets also use.
4. `security.LogSecurityEvent`, which only goes to slog and only authn and middleware use.

The REST variant is 19 copy-pasted `logAudit` helpers. Each one returns silently when its logger is nil. The logger arrives through a post-construction `SetAuditLogger` call that must be remembered once per handler in `internal/server/handlers.go`. That has already been forgotten once (the WIF handler). Each handler also hand-builds its own `changes` JSON (40 `json.Marshal(map[string]any{…})` sites). Whole packages (branding, notifier, webhook, event, signing keys) record nothing (PLT-013). Because audit lives in the transport, any new transport or caller of the service skips it.

## Evidence
Optional, fail-silent logger in every write handler (`internal/iam/handler_role.go:33-39`; the same shape appears in 19 files):
```go
func (h *RoleHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

func (h *RoleHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	if h.auditLogger == nil {
		return
	}
```
Wiring by memory, with a recorded miss (`internal/server/handlers.go:157-192`):
```go
al := application.AuditLogger
h.service.SetAuditLogger(al)
h.api.SetAuditLogger(al)
…
// Granting a keyless-auth trust rule is at least as audit-worthy as using one;
// this handler was the only write-path handler missing from this block.
h.wif.SetAuditLogger(al)
```
Contrast: gRPC has one choke point (`internal/server/grpc_audit_interceptor.go:26-95`). secpolicy writes its own audit row **inside the transaction** (`internal/secpolicy/service_setting.go:290-343`). mfa's admin reset writes an `authevent` instead (`internal/mfa/service_mfa.go:850-901`).

## Target pattern
TARGET-ARCHITECTURE R17. Use one `Auditor` port (kernel interface in `auditlog`) as a **required** constructor dependency of every service that mutates management state. Call it from the service with a typed `Change{Before, After}` that redacts sensitive fields, inside the unit of work where the write happens. This is the `secpolicy/service_setting.go` pattern. The gRPC interceptor then becomes a backstop or goes away. `authevent` stays for authentication telemetry. `security.LogSecurityEvent` merges into `authevent` or is limited to non-persistent debug logging.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/iam/handler_{api,permission,policy,role,service}.go` | handler `logAudit` copy + `SetAuditLogger` | ✅ Done |
| 2 | `internal/client/handler_client.go:32`, `handler_client_role.go` | handler `logAudit` copy (15 hand-built `changes` JSON) | ✅ Done |
| 3 | `internal/tenant/handler_tenant.go`, `handler_member.go`, `handler_setting.go` | handler `logAudit` copy | ✅ Done |
| 4 | `internal/idp/handler_provider.go`, `handler_registration_flow.go`, `handler_federation.go` | handler `logAudit` copy | ✅ Done |
| 5 | `internal/invite/handler_invite.go` | handler `logAudit` copy | ✅ Done |
| 6 | `internal/user/handler_user.go`, `handler_account.go`, `handler_profile.go:56`, `handler_setting.go`, `handler_user_consent.go`, `handler_user_trusted_device.go`, `handler_data_erasure.go` | 7 handler `logAudit` copies | ✅ Done |
| 7 | `internal/federation/handler_workload_identity_federation.go` | handler `logAudit` copy (was unwired until recently) | ✅ Done |
| 8 | `internal/server/handlers.go:157-192` | 20 `SetAuditLogger` calls by hand | ✅ Done |
| 9 | `internal/server/grpc_audit_interceptor.go` | single interceptor (good shape, wrong layer) | ✅ Done (pure backstop) |
| 10 | `internal/secpolicy/service_setting.go:290-343`, `repository_settings_audit.go` | separate `security_settings_audit` table, in-tx (good shape, separate store) | ✅ Done (`Recorder.InTx`; the separate store stays, see Fix 2026-12-26) |
| 11 | `internal/mfa/service_mfa.go:850-901` (`AdminResetMFA*`) | privileged admin action recorded only as an auth event | ✅ Done |
| 12 | `internal/branding/handler_{branding,email_template,sms_template}.go` | no audit at all | ✅ Done |
| 13 | `internal/notifier/handler_{email,sms}_config.go` | no audit at all (credential changes) | ✅ Done |
| 14 | `internal/webhook/handler_{endpoint,subscription,replay}.go` | no audit at all | ✅ Done |
| 15 | `internal/event/handler_config.go`, `service_management.go` | no audit at all | ✅ Done |
| 16 | `internal/oauth/handler_signing_key.go` | key rotate/retire/compromise unaudited | ✅ Done |
| 17 | `internal/platform/security/security.go:139` + 16 callers (`internal/authn/handler_*.go`, `service_*.go`, `platform/middleware/{rate_limit,security_middleware,csrf}.go`) | fourth channel, slog-only `LogSecurityEvent` (69 calls) | ✅ Done (limited to operational logging; ratchet) |

## How to enforce going forward
- An arch test that fails if any `handler_*.go` references `auditlog.` (audit belongs to services).
- A table-driven "audit inventory" test per service. Every exported mutating method (`Create|Update|Delete|Set*|Rotate*|…`) must call the auditor mock once.
- Constructors return an error when `Auditor` is nil (R15), so a forgotten wiring fails at boot rather than silently.

## Related
PLT-013 (the coverage gaps themselves), PLT-014 (what goes into audit payloads), ARC-001, ARC-003, ARC-012

## Fix 2026-11-28
Not touched. The smallest next step is to fold the 19 identical handler `logAudit` bodies into one `auditlog` helper.

## Fix 2026-11-28
Commit bc67e1fd. `auditlog.Record(r, logger, …)` is the one handler write path. The 19 `logAudit` methods (iam ×5, client, tenant ×2, user ×7, invite, idp ×3, federation) delegate to it. Call sites and recorded fields are unchanged. Test: `TestRecord` (fields passed through, nil logger, failed write).

## Fix 2026-11-28 (follow-up)
Not changed in this pass. Note for the next pass: rows 12–16 (branding, notifier, webhook, event, signing keys) and row 11 over REST are now covered by `auditlog.Backstop` (PLT-013) with a floor row (who, tenant, route, status). What is left is a detailed row per action (changes JSON), audit as a required service dependency, and `LogSecurityEvent`.

## Fix 2026-12-05
Commit 56e18231. Enforcement only; no audit path moved.
- New `tests/arch` rule `TestHandlersDoNotWriteAudit`: a `handler_*.go` outside `internal/auditlog` may not import `internal/auditlog`. The 21 files that still do (iam ×5, client, tenant ×2, user ×7, invite, idp ×3, federation, mfa) are the allow-list, which may only shrink as each domain moves its audit row into the service.
- Row 8 was already guarded: `internal/server/handlers_test.go` fails when a handler with an audit logger field is left unwired.
- Why not more: moving audit into services means a required `Auditor` constructor argument on ~20 services plus a typed `Change` design; that is one decision (the Change shape, redaction) and then ARC-012-sized constructor churn. Rows 12–16 already have a floor row through `auditlog.Backstop` (PLT-013).

**Tests:** tests/arch.

**DB:** none

## Fix 2026-12-05
Commits 752c00ad, dfa50c4e, e5455d5d (branch `arc-group-1`). This is the first step of "audit as a required service dependency".
- New `auditlog.Recorder` (`internal/auditlog/recorder.go`). `NewRecorder` refuses a nil logger. `Record(ctx, Event)` writes a typed `Change{Before, After}`: each side is a snapshot the service builds from non-secret fields. The actor comes from the verified request context, and a non-nil `Err` records `failure` without the error text.
- Row 7 (workload identity federation) is done. `NewWorkloadIdentityFederationService(WorkloadIdentityFederationDeps)` requires `Audit` and returns an error without it. `Create`/`Update`/`Delete` record their own rows: create keeps today's failure row, named by the requested name. The handler no longer imports `auditlog` and has no `SetAuditLogger`.
- Row 5 (invite) is done. `NewInviteService(InviteServiceDeps)` requires `Audit`. `SendInvite`/`ResendInvite`/`RevokeInvite` record on success, as the handler did, so a refused call still gets only the route backstop's floor row. `SendMemberInvite` (tenant member path) records nothing, as before. The handler no longer imports `auditlog`.
- Row 8: the `h.wif` and `h.invite` `SetAuditLogger` calls in `internal/server/handlers.go` are gone. The audit logger and recorder are built once in `internal/app/services.go`.
- **Audit content changes:**
  - A WIF update row now carries `{"before":…,"after":…}`, where it used to carry the flat after-snapshot. Create carries `{"after":…}` and delete carries `{"before":…}`; both used to be flat. The snapshot keys are the same.
  - An invite resend row carries `{"after":{"invite_id":…}}` instead of `{"update":{"invite_id":…}}`.
  - WIF CRUD over **gRPC** now also writes this detailed row, next to the interceptor's floor row. This is additive, and it is the point of moving audit into the service. Invite has no gRPC surface.
- shortcut: the row is written right after the repository write, not inside the same transaction. The WIF and invite services have no unit of work, and `ManagementAuditLogger` writes through its own repository. Upgrade when the logger can take a tx-bound repository (the secpolicy pattern).
- Left: iam ×5, client, tenant ×2, user ×7, idp ×3 and mfa handlers (the `TestHandlersDoNotWriteAudit` allow-list, now 19); rows 11–16 detailed rows (the backstop still writes a floor row); row 17 `LogSecurityEvent`; the interceptor becoming a pure backstop. Each domain follows the same recipe: add `Audit *auditlog.Recorder` to its deps, record in the service, and delete the handler's `logAudit`.

**Tests:** `TestNewRecorder_RequiresALogger` and `TestRecorder_Record` (auditlog): change encoding, one-sided change, failure without payload or user, unencodable snapshot, failed write. `TestWorkloadFederation_ServiceRecordsAudit` (federation): before/after on update, delete, a failed delete, and the nil-recorder refusal. The failed-create case is added to `TestWorkloadFederation_IssuedAudienceMustBeALinkedAPI`. `TestInviteService_RevokeInvite_AllowsPending` now asserts the row; `…_LosesRaceToAcceptance` asserts that none is written. New `TestNewInviteService_RequiresAnAuditRecorder`. `tests/arch`: `TestHandlersDoNotWriteAudit` allow-list −2; the setter-injection allow-list −2 (`WorkloadIdentityFederationHandler.SetAuditLogger`, `InviteHandler.SetAuditLogger`). Unit: auditlog, federation, invite, app, server, tests/arch.

**DB:** none

## Fix 2026-12-05
Commits f6e7763, 6f5ba33 (branch `arc-group-1-part2`). Rows 3 and 4 done, with the recipe of the previous pass: the service takes a required `*auditlog.Recorder`, records after a successful write, and the handler's `logAudit` is deleted.
- Row 4 (idp):
  - `NewIdentityProviderService(IdentityProviderServiceDeps)` records `identity_provider.create|update|set_status|delete`.
  - `NewRegistrationFlowService(RegistrationFlowServiceDeps)` records `registration_flow.create|update|set_status|delete|assign_roles|remove_role`.
  - `NewFederationService(FederationServiceDeps)` records `federated_identity.link` for `LinkIdentity` and `CompleteIdentityLink`, and `federated_identity.unlink`. The link-by-redirect and unlink rows keep tenant 0, as the handler wrote them.
  - The positional constructors became deps structs, so the variadic `cacheInvalidator` and `sessionService` arguments are gone.
- Row 3 (tenant):
  - `NewTenantService` records `tenant.create|update|set_status|delete`.
  - `NewTenantMemberService` records `tenant_member.create|invite|update_role|delete`. The member endpoints are `TenantHandler` methods, so this was needed before `TenantHandler.SetAuditLogger` could go.
  - `NewTenantSettingService(repo, audit)` records `tenant_setting.update_rate_limit|update_audit|update_maintenance`.
  - All three now return an error when the recorder is nil.
- Row 8: the `h.tenant`, `h.tenantSetting`, `h.identityProvider`, `h.registrationFlow` and `h.federation` `SetAuditLogger` calls are gone. The recorder is built once at the top of `initServices`.
- **Audit content changes.** Same actions, resource types, ids and tenants. Only the `changes` JSON changes:
  - An update row carries `{"after":…}`. It used to carry `{"update":<request>,"after":…}`. This applies to identity provider, registration flow and tenant updates, and to tenant set-status. The after-state is the same response DTO as before, so it still holds every field the request could set. For identity providers this also drops the redacted request copy: the DTO never carries the client secret, so the redaction helper (`redactUpdateSecret`) is deleted.
  - A set-status, role-assignment or link row carries `{"after":{…}}`. It used to carry `{"update":{…}}`. The keys inside are the same.
  - A member role change carries the member DTO plus `reason`. It used to carry the request and the DTO.
  - A tenant-setting row carries the changed section before and after: `{"before":{…},"after":{…}}`. It used to carry the posted keys and the after-section.
  - Tenant, member and tenant-setting writes over **gRPC** now also get this detailed row, next to the interceptor's floor row. This is additive, as for WIF. The idp services have no gRPC surface.
- Unchanged: a refused or failed call writes no detailed row, so only the route backstop's floor row records it, as before. The MTN-013 cross-tenant twin still comes from the logger, which reads the scope the handler's management gate put on the request.
- shortcut: the row is still written after the write, not inside its transaction (same limit as the previous pass).
- Left: iam ×5, client, user ×7 and mfa (the `TestHandlersDoNotWriteAudit` allow-list, now 14); rows 11–17; the interceptor as a pure backstop.

**Tests:**
- `TestIdentityProviderService_RecordsAudit`: the update row has no client secret, the set-status payload, and a failed write records nothing. It replaces the handler-level `TestIdentityProviderHandler_Update_RedactsSecretInAuditLog`.
- `TestNewIdentityProviderService_RequiresAnAuditRecorder` and `TestNewRegistrationFlowService` (refuses a nil recorder).
- Registration-flow create, delete and assign-roles success cases assert the row; a failed create asserts none. These replace the handler-level create-audit case.
- Federation: the unlink success and idempotent-link cases assert the row. `TestNewFederationService` covers the required recorder.
- Tenant: `TestTenantService_RecordsAudit` (including a refused system-tenant change), `TestNewTenantService_RequiresAnAuditRecorder`, `TestTenantSettingService_RecordsAudit` (before/after, failed merge, nil recorder), the owner-reassignment case asserts the row with its reason, and `TestNewTenantMemberService_RequiresAnAuditRecorder`.
- `TestRootITAction_AuditedInBothTenants` (MTN-013) now runs the handler over the real tenant service.
- `tests/arch`: `TestHandlersDoNotWriteAudit` allow-list −5; setter-injection allow-list −5; `TestConstructorsTakeNoVariadicDeps` allow-list −2 (`NewIdentityProviderService`, `NewFederationService`).
- Unit: idp, tenant, auditlog, invite, federation, app, server, cmd/server, tests/arch. The route golden is unchanged.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (third pass). Row 1 (iam) done, with the recipe of the earlier passes: the service takes a required `*auditlog.Recorder`, records after a successful write, and the handler's `logAudit` and `SetAuditLogger` are deleted.
- `NewAPIService(APIServiceDeps)`, `NewPermissionService(PermissionServiceDeps)`, `NewPolicyService(PolicyServiceDeps)`, `NewRoleService(RoleServiceDeps)` and `NewServiceService(ServiceServiceDeps)` replace the positional and variadic constructors. Each returns an error when `Audit` is nil. The iam package setters went into the same deps structs (ARC-003).
- Actions recorded, same names, resource types, ids and tenants as the handlers wrote: `api.create|update|set_status|delete`, `permission.create|update|set_status|delete`, `policy.create|update|set_status|delete`, `role.create|update|set_status|delete|add_permissions|remove_permission|attach_policy|detach_policy`, `service.create|update|set_status|delete|assign_policy|remove_policy`.
- Row 8: the five iam `SetAuditLogger` calls in `internal/server/handlers.go` are gone (9 left). The services are built once in `internal/app/services.go` with the shared recorder.
- **Audit content changes.** Only the `changes` JSON changes:
  - An update row carries `{"after":…}`. It used to carry `{"update":<request>,"after":…}`. The after-state is the same response DTO as before.
  - A set-status, add/remove-permission, role attach/detach-policy and service assign/remove-policy row carries `{"after":{…}}`. It used to carry `{"update":{…}}`. The keys inside are the same.
  - Create (`{"after":…}`) and delete (`{"before":{"id":…}}`) rows are unchanged.
  - api, permission, policy, role and service writes over **gRPC** now also get this detailed row, next to the interceptor's floor row. This is additive, as for tenant and WIF.
- Unchanged: a refused or failed call writes no detailed row (the route backstop's floor row records it). An idempotent role attach of an attached policy, or detach of an unattached one, still records its row, as the handler did. The actor comes from the verified request context, which is where the handler read it.
- shortcut: the row is still written after the write, not inside its transaction (same limit as the earlier passes).
- Left: client, user ×7 and mfa (the `TestHandlersDoNotWriteAudit` allow-list, now 9); rows 11–17; the interceptor as a pure backstop. `NewClientService` has 117 call sites and 19 hand-built `changes` payloads, so it is the next slice on its own.

**Tests:**
- `TestNewIAMServices_RequireAnAuditRecorder` (all five constructors refuse a nil recorder) and `TestNewIAMServices_WireTheirDeps` (`internal/iam/audit_test.go`).
- Success cases assert the row and a refused or failed case asserts none: `TestPermissionService_SetStatus`, `TestPolicyService_SetStatusByUUID`, `TestRoleService_SetStatusByUUID`, `TestRoleService_Create` (the tenant is the one resolved from the UUID), `TestAPIService_Create`, `TestServiceService_Create`, `TestDeleteInvalidatesHoldersOfRemovedPermissions` (API and service delete; a failed invalidation records nothing).
- `TestRoleService_ChangeRolePolicy` asserts the attach and detach rows with their payload, and no row on every refused path. It replaces the handler-level audit assertions in `TestRoleHandler_AttachDetachPolicy`.
- `tests/arch`: `TestHandlersDoNotWriteAudit` allow-list −5; setter-injection allow-list −5; `TestConstructorsTakeNoVariadicDeps` allow-list −5.
- Unit: iam, auditlog, app, server, cmd/server, tests/arch. Integration tests touched (`TestAPIIdentifier_UniqueAcrossTenants`, the role-policy test in `tests/integration/repository`) are vetted with `-tags integration` but were not run: no Docker here. The route golden is unchanged.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (fourth pass). Row 2 (client) done and row 6 started (user setting), with the recipe of the earlier passes: the service takes a required `*auditlog.Recorder`, records after a successful write, and the handler's `logAudit` and `SetAuditLogger` are deleted.
- `NewClientService(ClientServiceDeps)` replaces the 15-argument positional constructor and returns an error when `Audit` is nil. The variadic cache invalidator became `ClientServiceDeps.CacheInvalidator`; `firstCacheInvalidator` is deleted.
- Client actions recorded, same names, resource types, ids and tenants as the handler wrote: `create|update|set_status|rotate_secret|delete|add_apis|remove_api|add_api_permissions|remove_api_permission|add_connection|update_connection|remove_connection|assign_role|remove_role` on `client`, and `create|update|delete` on `client_uri` (`update` covers both a single URI update and the replace-all call, as before).
- `NewUserSettingService(db, repo, userRepo, audit)` records `user_setting.create_or_update` and `user_setting.delete`. The tenant is the request's, or 0 on a route without one, as the handler wrote it.
- Row 8: the `h.client` and `h.userSetting` `SetAuditLogger` calls are gone (7 left). Both services are built once in `internal/app/services.go` with the shared recorder.
- **Audit content changes.** Only the `changes` JSON and one resource id change:
  - A client or client-URI update row carries `{"after":…}`. It used to carry `{"update":<request>,"after":…}`. The after-state is the same response DTO as before.
  - Set-status, rotate-secret, remove-api, remove-api-permission, remove-connection and role rows carry `{"after":{…}}`. They used to carry `{"update":{…}}`. The keys inside are the same.
  - add-apis, add-api-permissions, add-connection and update-connection rows carry `{"after":{…}}` built from the service arguments with the request's JSON keys. They used to carry `{"update":<request>}`. add-api-permissions adds `api_id` (it was only in the URL); update-connection adds `connection_id`; add-connection records the resolved `enabled` (an omitted field is `true`, which is what was stored).
  - **Fix:** a client-URI create row now names the URI just written. The handler named `(*ClientURIs)[0]`, the client's first URI, which is a different row whenever the client already had one.
  - Create, delete and the replace-all URI rows are unchanged. The user-setting rows are unchanged.
  - Client writes over **gRPC** now also get this detailed row, next to the interceptor's floor row. This is additive, as for iam and tenant. User settings have no gRPC surface.
- Unchanged: a refused or failed call writes no detailed row (the route backstop's floor row records it). The actor comes from the verified request context, which is where the handler read it.
- shortcut: the row is still written after the write, not inside its transaction (same limit as the earlier passes).
- Left: user ×6 (account, profile, user, consent, trusted device, data erasure; 48 `logAudit` calls, several of them failure rows) and mfa — the `TestHandlersDoNotWriteAudit` allow-list, now 7; rows 11–17; the interceptor as a pure backstop.

**Tests:**
- `TestNewClientService_RequiresAnAuditRecorder` and `TestClientService_RecordsAudit` (`internal/client/audit_test.go`): set-status payload, a failed write records nothing, the URI-create row names the created URI, role assign/remove rows, and no row on a refused or failed role change.
- `TestUserSettingService_RecordsAudit`: the delete row under the request tenant, no row when the setting is another user's, and the nil-recorder refusal.
- Test call sites moved mechanically to `newTestClientService` (positional, supplies a discarding recorder) and `newUserSettingSvcDB`.
- `tests/arch`: `TestHandlersDoNotWriteAudit` allow-list −2; setter-injection allow-list −2 (`ClientHandler.SetAuditLogger`, `UserSettingHandler.SetAuditLogger`); `TestConstructorsTakeNoVariadicDeps` allow-list −1 (`NewClientService`).
- Unit: client, user, auditlog, app, server, cmd/server, tests/arch. `go vet -tags integration ./tests/integration/...` and `-tags e2e ./tests/e2e/` are clean; no integration test touches these constructors. The route golden is unchanged.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (fifth pass). Row 11 is done and row 6 moved forward (consent, trusted device, data erasure). The recipe is the same as in the earlier passes: the service takes a required `*auditlog.Recorder` and records after the write, and the handler's audit helper and `SetAuditLogger` are deleted.
- Row 11 (mfa): `NewMFAService(MFAServiceDeps)` replaces the 13-argument positional constructor. It returns an error when `Audit` is nil. `AdminResetMFA` and `AdminResetMFAMethod` record `mfa.admin_reset` / `mfa.admin_reset_method` on `user_mfa`, on success and on failure, as the handler did. The geo resolver is now `MFAServiceDeps.Geo`, and `SetGeoResolver` is gone (ARC-012).
- Row 6, consent: `NewUserConsentService(repo, audit)`.
  - The new `Grant` method is the self-service grant. It records `consent.record`.
  - `Record` stays the registration path inside its transaction. It writes no audit row, as before.
  - `Withdraw(ctx, ConsentWithdrawal)` records `consent.withdraw`. An admin withdrawal names the subject user; a self-service one names no resource. This matches what the handlers wrote.
- Row 6, trusted devices: `NewUserTrustedDeviceService(repo, audit)`. `DeleteDevice` (self, `device.delete`) and the new `RevokeUserDevice` (admin, `device.admin_revoke`) record their rows. The ownership checks stay in the handlers (ARC-009).
- Row 6, data erasure: `NewDataErasureService(DataErasureServiceDeps)` records `erasure.request_create`. That includes a repeated request that returns the open request, as the handler did. `RequestErasureInput.UserUUID` names the subject.
- Row 8: the `h.userConsent`, `h.userTrustedDevice`, `h.dataErasure` and `h.mfa` `SetAuditLogger` calls are gone. Three are left: user, profile and account.
- **Audit content changes.** Actions, resource types, ids, tenants and actors stay the same. Only the `changes` JSON changes:
  - A consent grant carries `{"after":{"consent_type":…,"policy_version":…}}`. It used to carry the request DTO under `after`, with the same two keys.
  - A consent withdrawal carries `{"after":{"consent_type":…}}`. It used to carry `{"withdraw":{"consent_type":…}}`.
  - An MFA reset carries `{"after":{"method":…}}`. It used to carry `{"method":…}`.
  - An erasure request carries `{"after":{"target_user_id":…,"reason":…}}`. It used to carry `{"action":"erasure_request_created","target_user_id":…,"reason":…}`. The `action` key only repeated the row's action.
  - Trusted-device rows are unchanged.
- Unchanged: a refused or failed consent, device or erasure call writes no detailed row; the route backstop's floor row records it. None of these services has a gRPC surface.
- shortcut: the row is still written after the write, not inside its transaction. This is the same limit as in the earlier passes.
- Left:
  - User, account and profile. They are the `TestHandlersDoNotWriteAudit` allow-list, now 3 entries, with about 40 `logAudit` calls, several of them failure rows.
  - They are not a mechanical move. `ProfileService.CreateOrUpdateSpecificProfile` serves four actions (self and admin, create and update) and the gRPC handler, so the service cannot tell which action it runs without a new input. The user service methods are shared with `handler_user_grpc.go` in the same way.
  - Rows 12–17, and making the interceptor a pure backstop.

**Tests:**
- `TestNewMFAService_RequiresAnAuditRecorder` and `TestMFAService_AdminReset_RecordsAudit` (`internal/mfa/audit_test.go`). They cover reset-all and reset-one-method, success and failure, and check the tenant, actor, subject and payload. They replace the handler-level `TestMFAHandler_AdminReset_WritesAuditRow`.
- In `internal/user/audit_test.go`:
  - `TestNewUserServices_RequireAnAuditRecorder`.
  - `TestUserConsentService_RecordsAudit`: a grant; the registration path writes no row; admin and self withdrawals.
  - `TestUserTrustedDeviceService_RecordsAudit`: both actions; a failed delete records nothing.
  - `TestDataErasureService_RecordsAudit`: a new request, a repeated request, a failed create.
- `tests/arch`: the `TestHandlersDoNotWriteAudit` allow-list is down by 4. The setter-injection allow-list is down by 5: four `SetAuditLogger` entries and `mfaService.SetGeoResolver`.
- Unit tests pass for mfa, user, app, server, cmd/server and tests/arch.
- `go vet -tags integration ./tests/integration/...` and `go vet -tags e2e ./tests/e2e/` are clean. No integration test builds these services.
- The route golden is unchanged.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (sixth pass). Row 6 is done, and with it row 8: no handler writes audit any more. The recipe is the one of the earlier passes: the service takes a required `*auditlog.Recorder` and records after a successful write, and the handler's `logAudit` and `SetAuditLogger` are deleted.
- Profile: `NewProfileService(db, profileRepo, userRepo, audit, opts...)` returns an error without the recorder.
  - The earlier pass stopped here because one service call serves six actions. The new `ProfileOp` (`profile.create|update|delete|admin_create|admin_update|admin_delete`) is the first argument of `CreateOrUpdateSpecificProfile` and `DeleteByUUID`; each REST route passes the op it serves. `CreateOrUpdateProfile` records `profile.create_or_update`.
  - The gRPC profile handler is an admin surface, so it passes the `admin_*` ops.
- Account: `NewAccountService(AccountServiceDeps)` replaces the 18-argument positional constructor (ARC-012 row 1). It returns an error without `Audit` or `Sessions`.
  - It records `account.initiate_email_change|verify_email_change|change_username|change_password|delete|send_phone_verification|verify_phone|revoke_other_sessions|revoke_session|revoke_all_sessions|verify_backup_code` and `user.deletion_cancel`, on the caller's own account as the handler did. `verify_backup_code` is unauthenticated and still names no tenant, actor or resource.
  - Revoking one or all of the caller's sessions now goes through the new `AccountService.RevokeSession` / `RevokeAllSessions`, which call the same session service and record the row. To inject that session service, the `user.SessionService` adapter over authn moved from `internal/server` to `internal/app/adapters_user_sessions.go` and is handed to the server as `Application.UserSessionService`.
- User: `NewUserService(UserServiceDeps)` replaces the 14-argument positional constructor (ARC-012 row 3). It returns an error without `Audit`.
  - It records `user.create|update|set_status|verify_email|verify_phone|set_password|delete|assign_roles|remove_role|force_password_change|revoke_all_sessions|link_identity` on `user`/`user_identity`, and `user.revoke_session` on `session`. The audited methods are thin wrappers in `service_user_audit.go` over the unchanged implementations.
  - Unlock and admin identity unlink were orchestrated in the handler. They are now `UserService.UnlockUser` and `UserService.AdminUnlinkIdentity`, which record `user.unlock` / `user.unlink_identity`. The lockout clearer and the identity unlinker are `UserServiceDeps` fields; `UserHandler.SetLockoutClearer` and the variadic `NewUserHandler(…, identityUnlinker)` are gone.
- `auditlog.Record`, the handler-side helper, had no caller left and is deleted with its test. `internal/server/handlers_test.go` lost the test that checked every handler's `auditLogger` was wired: no handler has one, and `TestHandlersDoNotWriteAudit` now refuses any handler that imports `auditlog`.
- **Audit content changes.** Actions, resource types, ids, tenants and actors are the same. Only the `changes` JSON changes, in the same way as the earlier passes:
  - Rows that carried `{"update":{…}}` now carry `{"after":{…}}` with the same keys (account rows, set-status, verify, set-password, remove-role, force-password-change, revoke-session, unlock, link, unlink, deletion-cancel, backup-code).
  - Update rows (`user.update`, `profile.update`, `profile.admin_update`) carry `{"after":…}`. They used to carry `{"update":<request>,"after":…}`. The after-state is the same result as before.
  - `user.assign_roles` carries `{"after":{"role_ids":[…]}}`, the request's key. `user.set_status` carries `{"after":{"status":…}}`.
  - `user.remove_role` names the role by its parsed UUID, so a role id sent in upper case is recorded in lower case.
  - `user.force_password_change` records the flag the call set. REST always sets `true`, as before; gRPC can clear it, and its row then says `false`.
  - User, profile and force-password writes over **gRPC** now also get this detailed row, next to the interceptor's floor row. This is additive, as for the other domains.
- Unchanged: a refused or failed call writes no detailed row; the route backstop's floor row records it. The unlock refusal without a clearer is still 503 "Unlock is not available".
- One response text changed, on a path production never takes: an admin unlink with no identity unlinker wired now answers 500 "Failed to unlink identity" instead of 500 "Identity unlink service unavailable". `internal/app` always wires the idp federation service.
- shortcut: the row is still written after the write, not inside its transaction. This is the same limit as in the earlier passes.
- Left: rows 9, 10 and 12–17.

**Tests:**
- `internal/user/audit_test.go`:
  - `TestProfileService_RecordsAudit` (every op, the delete payload, a refused delete, the nil recorder) and `TestProfileHandlers_NameTheirAuditOp` (each REST route passes its op). The gRPC profile tests assert the `admin_*` ops.
  - `TestAccountService_RecordsAudit`: deletion, a refused deletion, the admin cancel, session revocation (one, all, others) and failed revocations. `TestAccountService_VerifyBackupCode_IssuesThroughLoginAndLogsEvent` asserts the unauthenticated row, and none on a wrong code. `TestNewAccountService` refuses a missing recorder or session service.
  - `TestUserService_RecordsAudit` (the set-password row holds no password; a refused call records nothing; the nil recorder). It replaces the handler-level "the audit trail never records the password" case.
  - `TestUserService_UnlockUser`: both identifiers cleared; unavailable without a clearer; a user outside the tenant; a failed clear.
  - `TestUserService_AdminUnlinkIdentity`: the row and the unlinker's arguments; a more privileged target is refused before anything is unlinked; a failed unlink; no unlinker. The handler test now covers only parsing and error mapping.
- `tests/arch`: the `TestHandlersDoNotWriteAudit` allow-list is empty. The setter-injection allow-list is down by 4 (`SetAuditLogger` on the account, profile and user handlers; `UserHandler.SetLockoutClearer`). The variadic-constructor allow-list is down by 2 (`NewAccountService`, `NewUserHandler`).
- Unit: user, auditlog, app, server, cmd/server, tests/arch. `go vet -tags integration ./tests/integration/...` and `go vet -tags e2e ./tests/e2e/` are clean; no integration test builds these services. No Docker here, so no integration test was run. The route golden is unchanged.

**DB:** none

## Fix 2026-12-05
Branch `arc-group-1` (seventh pass). Rows 12, 13, 15 and 16 are done and row 14 is partly done. The recipe is the one of the earlier passes: the service takes a required `*auditlog.Recorder` and its constructor returns an error without one; the service records after a successful write. These routes had only the route backstop's floor row (PLT-013) until now.
- Row 13 (notifier): `NewEmailConfigService(repo, audit)` and `NewSMSConfigService(repo, audit)` record `email_config.update` / `sms_config.update`. The change has the stored config before and after, without the password or auth token. `after.password_changed` / `after.auth_token_changed` says whether a new secret was sent. A first save has no `before`.
- Row 12 (branding):
  - `NewBrandingService(repo, audit)` records `branding.create|update|activate|restore_system|delete|set_logo`. The snapshot has every theme field except the logo bytes. `set_logo` records the URL, content type and size, and goes to the theme's own tenant.
  - `NewEmailTemplateService(repo, audit)` and `NewSMSTemplateService(repo, audit)` record `email_template.*` / `sms_template.*` `create|update|set_status|delete`. The snapshot has the name, subject or description, body, status and default flag.
- Row 14 (webhook): `NewWebhookEndpointService(repo, audit)` records `webhook_endpoint.create|update|set_status|delete`. The signing secret is never recorded; `after.secret_rotated` says whether an update rotated it. Subscriptions (`handler_subscription.go`) and replay (`handler_replay.go`) still call repositories from the handler. Moving them behind a service is ARC-009 work: their handler checks run in a fixed order (endpoint lookup, then body decode, then event type), and a service would change it. They keep the backstop's floor row.
- Row 15 (event): `NewEventRouteService(…, audit)` records `event_route.create|update|delete`. `NewTenantEventTypeConfigService(…, audit)` records `tenant_event_type.set_enabled`, with the event type key and the enabled flag before and after.
- Row 16 (signing keys): `NewKeyRotationService(KeyRotationServiceDeps{Repo, DB, Audit})` replaces the variadic `(repo, db ...*gorm.DB)` constructor (ARC-012). It records `signing_key.rotate` (the new and previous kid), `signing_key.retire` and `signing_key.mark_compromised` (whether it was signing, and the replacement kid). Signing keys are global, so the row goes to the operator's own tenant, which is where the backstop's floor row went. Once retire or compromise has changed the row, a failed key reload still records the row, with outcome `failure`.
- **Audit content change.** On these routes a successful write now leaves one detailed row (action `<resource>.<verb>`, resource type and id, `changes` with before/after) instead of the backstop's floor row (`http.<method>` on the route pattern with `{"status":…}`). The recorder marks the request as audited, so the backstop does not add a second row. A refused or failed call still gets only the floor row, as for the other domains.
- No response, status code or route changed; the route golden is unchanged.
- shortcut: the row is still written after the write, not inside its transaction. This is the same limit as in the earlier passes.
- Left: row 14 subscriptions and replay (with ARC-009), row 17 `LogSecurityEvent`, row 10 (in-transaction write), and row 9 (the interceptor as a pure backstop).

**Tests:**
- `internal/notifier/audit_test.go`: `TestNewConfigServices_RequireAnAuditRecorder`, `TestEmailConfigService_Update_RecordsAudit` (first save, before/after, no password or ciphertext in the row, a failed save records nothing) and `TestSMSConfigService_Update_RecordsAudit`.
- `internal/branding/audit_test.go`: `TestNewBrandingServices_RequireAnAuditRecorder`, `TestBrandingService_RecordsAudit` (create, update, delete, activate, a logo upload without its bytes, and no row for a refused or failed write) and `TestTemplateServices_RecordAudit`.
- `internal/webhook/audit_test.go`: `TestNewWebhookEndpointService_RequiresAnAuditRecorder` and `TestWebhookEndpointService_RecordsAudit` (no secret in the row, a rotated secret, set-status, delete, and no row for a missing endpoint or a failed delete).
- `internal/event/audit_test.go`: `TestNewEventServices_RequireAnAuditRecorder`, `TestEventRouteService_RecordsAudit` (including another tenant's route) and `TestTenantEventTypeConfigService_RecordsAudit`.
- `internal/oauth/signing_key_audit_test.go`: `TestNewKeyRotationService_RequiresAnAuditRecorder` and `TestKeyRotationService_RecordsAudit` (rotate in the operator's tenant, compromise of the signer, retire, and no row for a refused retire).
- `tests/arch`: the `TestConstructorsTakeNoVariadicDeps` allow-list is down by one (`NewKeyRotationService`).
- Unit tests pass for notifier, branding, webhook, event, oauth, auditlog, app, server, cmd/server and tests/arch. `go vet -tags integration ./tests/integration/...` and `go vet -tags e2e ./tests/e2e/` are clean; no integration test builds these services. No Docker here, so no integration test was run.

**DB:** none

## Fix 2026-12-06
Branch `arc-b-audit-in-tx` (ADR-0005 unit B). Rows 9, 14 and 17 are done, and the audit row can now be written inside the business transaction (the row 10 shape).
- **In-transaction write.** `ManagementAuditLogRepository.Create` joins the transaction the context carries (`database.Conn`), so a service that calls `Recorder.Record` inside `database.RunInTx` commits or rolls back the row with its change. Inside a transaction it writes in a savepoint, so a failed audit insert still never fails the mutation (the existing best-effort contract). The logger marks the request as audited through the new `database.AfterCommit`, so a backstop learns of the row only once it has committed; a rolled-back change keeps its floor row. Outside a transaction nothing changes (gorm already wrapped the insert in its own transaction).
- `database.AfterCommit(ctx, fn)`: runs fn after the outermost `RunInTx` commits, at once without a transaction, never after a rollback or a failed commit.
- `Recorder.Record` documents that a failure row (`Err` set) belongs outside the transaction it reports on.
- **Row 14 (webhook).** New `webhook.SubscriptionService` (`NewSubscriptionService(SubscriptionServiceDeps)`) and `webhook.ReplayService` (`NewReplayService(ReplayServiceDeps)`), both with a required recorder. The handlers hold only the service (ARC-009 rows 8 and 9).
  - Subscriptions record `webhook_endpoint.add_subscription` (`after`) and `webhook_endpoint.remove_subscription` (`before`) with `event_type_id` and `event_type_key`, on the endpoint. The link and its row run in one `RunInTx`: this is the first audited write that commits with its audit row.
  - Replay records `webhook_endpoint.replay` on the endpoint (`after.event_id`), and `webhook_endpoint.replay_all` (`after.event_id`, `replayed`, `total`) for the replay to every active endpoint.
  - The check order is unchanged: the handler resolves the endpoint (`SubscriptionService.Endpoint`) before it reads the body, so an unknown endpoint with a bad body is still 404. Same responses, messages and status codes. The event-type port is narrowed to the two calls the service makes (`FindByID`, `FindByUUID`).
  - `WebhookEndpointEventRepository.WithTx` had no caller and is deleted; its queries use `Conn(ctx)`.
- **Row 9 (gRPC interceptor).** It is now a pure backstop: a call whose service recorded its own row gets no floor row; a refused or failed call, or an RPC whose service records nothing, still gets it. Before calling the handler, the interceptor puts the caller on the audit trail (`middleware.AuditCaller`: transport, method, principal), and `Recorder.Record` adds it as `"caller"` to the service's row. A service principal has no user id, so without this the detailed row would no longer say which control-plane service made the call.
- **Row 17 (`LogSecurityEvent`).** TARGET-ARCHITECTURE R17 allows "merges into authevent or is limited to non-persistent debug logging". Merging would add new persisted rows on every login path, which is a behaviour change, so it is limited: the doc comment now says it is operational slog output and not an audit record (the SOC2/ISO "audit" wording is gone), and the new `TestLogSecurityEventCallsOnlyShrink` ratchet holds the calls at 71. Durable security facts go to authevent or the management audit log.
- **Audit content changes.**
  - Webhook subscription and replay writes now leave one detailed row instead of the REST backstop's floor row (`http.post|delete` on the route pattern). A refused or failed call still gets only the floor row.
  - gRPC mutations whose service records a row now leave that row only; the interceptor's floor row (`create|update|…` on the RPC name) is no longer added next to it. The service row carries `"caller":{"transport":"grpc","method":…,"principal":…}`, the same three keys the floor row carried.
  - The floor row's `changes` keys are the same; they are now encoded in struct order (`transport`, `method`, `principal`).
- No route, response or status code changed; the route golden is unchanged.
- Left (row 10): every other audited service still records right after its write, outside its transaction, because its writes still go through `WithTx` repositories, which `Conn` keeps and the ctx does not see. Each domain moves its writes and its `Record` call into one `RunInTx` as unit C migrates it. secpolicy's own `security_settings_audit` table stays.

**Tests:**
- `internal/platform/database`: `TestAfterCommit` (no transaction, after the outermost commit in order, dropped on rollback, dropped on a failed commit).
- `internal/auditlog/in_transaction_test.go`: `TestManagementAuditLogger_WritesInsideTheBusinessTransaction` (the row commits with the change and the trail is marked only after commit; a failed audit insert rolls back to its savepoint and the change commits; a rolled-back change takes its row and leaves the trail unmarked; outside a transaction it is unchanged).
- `internal/server`: `TestGRPCAuditInterceptor_IsABackstopForTheServiceRow` (service row only, with the caller; a silent service still gets the floor row). The existing interceptor tests pass unchanged.
- `internal/webhook/audit_subscription_test.go`: `TestNewSubscriptionAndReplayServices_RequireTheirDeps`, `TestSubscriptionService_RecordsAuditInItsTransaction` (both rows written inside the transaction; a failed write, a failed delete and another tenant's event type record nothing), `TestReplayService_RecordsAudit`. The handler tests now run over the real services (`newSubscriptionHandler`, `newReplayHandler`); only their constructor calls changed. `TestWebhookEndpointEventRepository_JoinsTheCtxTransaction` replaces the `WithTx` test.
- `tests/arch`: `maxWithTxMethods` 212 → 210; `TestHandlersHoldNoRepositories` allow-list −5 (the webhook replay and subscription handlers); new `TestLogSecurityEventCallsOnlyShrink` (71).
- Unit: platform/database, platform/middleware, platform/security, auditlog, webhook, app, server, cmd/server, tests/arch. `go vet -tags integration ./tests/integration/...` and `go vet -tags e2e ./tests/e2e/` are clean. No Docker here, so the savepoint path was checked with sqlmock only, not against Postgres.

**DB:** none

## Fix 2026-12-06

Row 10, iam (ADR-0005 unit C, part 2, branch `arc-c-iam-mfa-tx`): every audited iam mutation (api, permission, policy, role including attach/detach policy, service including assign/remove policy) now writes its audit row inside its own `database.RunInTx`, with the transaction ctx, so the row commits or rolls back with the change.
- An idempotent no-op (assigning an already-assigned policy, removing a missing role permission) still records its row, as before.
- The authz cache invalidation and the auth event still run after the commit. Where that invalidation fails (API, permission, role and service mutations), the request still fails, but the committed change now keeps its audit row; before, the row was skipped. `TestDeleteInvalidatesHoldersOfRemovedPermissions/API_delete:_invalidation_failure_is_reported` now expects the row.
- The service create/update snapshot reads its API and policy counts with the outer ctx, so a failed count (presentational, error swallowed) cannot abort the transaction.
- Test: `TestDeleteInvalidatesHoldersOfRemovedPermissions` asserts the API-delete and service-delete rows are written inside the transaction (`captureAuditLogger.inTx`).

Left (row 10): the other domains as unit C migrates them; secpolicy's separate `security_settings_audit` store.

## Fix 2026-12-06

Row 10, client (ADR-0005 unit C, part 3, branch `arc-c-client-tx`): every audited client mutation that runs in a transaction (create, update, set status, delete; add/remove API; add/remove API permission; add/update/remove connection; rotate secret; create/update/delete/replace URIs) now writes its audit row inside its own `database.RunInTx`, with the transaction ctx, as the last step before commit, so the row commits or rolls back with the change.
- The auth event and the user-context cache invalidation still run after the commit, as before; the audit row now precedes the auth event instead of following it.
- `assign_role` and `remove_role` open no transaction and are unchanged.
- Tests: `TestClientService_RecordsAudit` asserts the `set_status` and `create_uri` rows are written inside the transaction (`captureAuditLogger.inTx`).

Left (row 10): the other domains as unit C migrates them; secpolicy's separate `security_settings_audit` store.

## Fix 2026-12-06

Row 10, event, webhook, branding and federation (ADR-0005 unit C, part 4, branch `arc-c-event-webhook-branding-federation`): no audit row moved. These domains' only transactional mutations are the webhook subscription add/remove, which already record inside their `RunInTx`. Their other audited mutations (branding and template CRUD, webhook endpoint CRUD, event routes, tenant event-type toggles, workload identity federations) are a single write each, open no transaction, and still record right after the write. Wrapping each in `RunInTx` needs a `*gorm.DB` in the branding and webhook endpoint services, which they do not take today; that is left to the pass that gives every audited service one unit of work.

Left (row 10): tenant, idp, invite, user and the single-write services above; secpolicy's separate `security_settings_audit` store.

## Fix 2026-12-06

Row 10, tenant and invite (ADR-0005 unit C, part 5, branch `arc-c-tenant-invite-tx`):
- The tenant service's four audited mutations (`tenant.create`, `tenant.update`, `tenant.set_status`, `tenant.delete`) write their audit row inside the unit of work's transaction, with the transaction ctx, as the last step before commit. The wrappers that recorded after the commit are folded into the methods. Nothing fallible follows the commit (only the cache invalidation), so a row is written exactly when it was before. Test: `TestTenantService_RecordsAudit/the_row_is_written_inside_the_change's_transaction`.
- Not moved, on purpose: the member service's `tenant_member.create`, `update_role` and `delete`, and `invite.send`. Each one runs a step that can fail after the commit (the access invalidation, the post-commit user read in the audit payload, or the invite email). Today a failure there skips the row; inside the transaction the row would commit anyway, which would change behaviour. `invite.resend` and `invite.revoke` open no transaction.

Left (row 10): the member and invite rows above, idp, user and the single-write services; secpolicy's separate `security_settings_audit` store.

## Fix 2026-12-06

Row 10, idp (ADR-0005 unit C, part 9, branch `arc-c-forwarding-adapters`):
- `internal/idp/service_provider.go`: `identity_provider.create`, `update`, `set_status` and `delete` write their audit row inside their `RunInTx`, with the transaction ctx, as the last step before commit. The wrappers that recorded after the commit are folded into the methods. Nothing fallible follows the commit (only the user-context cache invalidation), so a row is written exactly when it was before; the snapshots are unchanged (the create and update snapshot is built from the same re-read row).
- `internal/idp/service_registration_flow.go`: `registration_flow.delete` and `assign_roles` likewise; nothing fallible follows their commit.
- Not moved, on purpose: `registration_flow.create`, `update`, `set_status` and `remove_role`. Each re-reads the flow after the commit (`GetByUUID`), and a failed re-read skips the row today; inside the transaction the row would commit anyway, which would change behaviour. The federated-identity link and unlink rows and `idp`'s other single-write services are unchanged.
- Tests: the idp `captureAuditLogger` notes whether each row was written inside the transaction ctx carries; `TestIdentityProviderService_Create/success`, `TestIdentityProviderService_DeleteByUUID/success_→_deleted_clears_child_rows`, `TestIdentityProviderService_RecordsAudit` (update, set status) and the registration-flow `Delete` and `AssignRoles` success tests assert it.

Left (row 10): the tenant-member and invite rows from part 5, the four registration-flow rows above, user, and the single-write services; secpolicy's separate `security_settings_audit` store.

## Fix 2026-12-25

Row 10, user (branch `batch-5`): the ten admin changes to a user (`user.create`, `update`, `set_status`, `verify_email`, `verify_phone`, `set_password`, `force_password_change`, `delete`, `assign_roles`, `remove_role`) write their audit row inside their `RunInTx`, as the last step before commit. The wrappers in `service_user_audit.go` that recorded after the commit are folded into the methods. Verify email, verify phone and force password change opened no transaction before; they do now. Nothing that can fail the call follows any of the commits.

Found on the way and fixed: **`PUT /users/{id}/force-password-change` answered 404 for every user**, so the console's "Force Password Change" never worked. The tenant check reads the user's identities and the lookup did not load them; the unit test's mock always supplied them.

Tests: `TestUserService_AuditRowIsInTheChangesTransaction` (all ten), `TestUserAdminChanges_LandWithOneAuditRow` (integration: nine actions over REST, each takes effect and leaves one row), and the force-password-change unit test now returns identities only when they are asked for.

Left (row 10): the tenant-member and invite rows from part 5, the four registration-flow rows from part 9, the user domain's profile, settings, account, session and identity-link rows, and the single-write services; secpolicy's separate `security_settings_audit` store.

## Fix 2026-12-26

Row 10, the rest. `auditlog.Recorder` now opens the transaction itself: a service makes its write and calls `Record` inside `audit.InTx(ctx, func(ctx) error { … })`, so no service needs a database handle for it, and cache drops, emails and auth events come after it returns.

Moved into the transaction of their change: tenant members (add, role, remove), registration flows (create, update, status, remove role), invites (resend, revoke), client roles, branding (all seven writes), email and SMS templates, email and SMS configuration, event routes and types, webhook endpoints, tenant settings, workload federations, linked identities, admin MFA resets, erasure requests, admin cancellation of a deletion, and the user's own profile, settings, consents, devices, email, username, phone, password, other sessions and account deletion.

Found on the way and fixed:
- **IP restriction rules had no audit row of their own**, only the route's floor row, so the log did not say which address was allowed or denied. They now record the rule before and after.
- **An identity linked through the provider redirect was recorded with tenant 0**, which no tenant's audit log shows. Both link flows now record in the provider's tenant, and a repeated link that changes nothing records nothing.
- **Activating a branding deactivated the others first, without a transaction**: a failure in between left the tenant with no active branding.
- **An admin MFA reset was seven separate writes**: a failure halfway left the user with some factors and wrong flags. The self-service reset had the same gap.

Tests: `TestDocumentedWrites_*` and `TestSelfService_WorksOnTheRealSchema` (integration) ask Postgres, for each of about 110 writes, whether the audit row's transaction had written anything before the row (`watchAuditTransactions`). Thirty of the console's writes failed it at first, after the member, invite and registration-flow rows had been moved.

Outside the transaction on purpose:
- Sending an invite: the row follows the email, because a failed email removes the invite.
- Ending one session and signing out everywhere: the session ends first and its refresh tokens follow as best effort; a transaction would bring the session back when the second step fails.
- Signing-key actions, webhook replays and failed mutations record an outcome, which is known only afterwards.
- Security settings keep `security_settings_audit`, already written in their transaction; the management log has the route's floor row.

Unchanged: a failed audit insert does not fail the change (it is written in a savepoint, logged and counted in `audit_write_failures_total`).
