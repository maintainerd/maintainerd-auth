# ARC-001: Security guards (step-up, tenant boundary, rate limiting) are composed by hand per route/handler, so sibling paths diverge

| Field | Value |
|---|---|
| Status | ✅ Done (row 18 is a different, membership-based rule and stays as is; throttle placement in handlers is ARC-009 layer work) |
| Type | Security-relevant design · Consistency |
| Severity | High |
| Confidence | Confirmed |
| Component | `internal/*/routes.go` (16 routers), `internal/*/handler_*_grpc.go`, `internal/authn`, `internal/mfa`, `internal/user`, `internal/server` |

## Summary
No guard has a single declared policy. Each `routes.go` decides route by route whether to chain `middleware.RequireStepUp`. Each gRPC handler writes its own `resolveTenant` and decides whether to call a caller-tenant check. Each flow decides whether rate limiting lives in the handler or the service, and whether it records attempts as well as checking them. The result is that the *same* guard is present on one path and missing on its sibling. The code's own comments record past misses ("this lane was missed"). This is the structural root of AUN-001, AUN-002, IAM-001, IAM-020 and IDP-002. Until the policy is declared once and tested, every new endpoint is another chance to forget.

## Evidence
Step-up: a client update is gated, a webhook update right next to it is not (`internal/client/routes.go:46-47` vs `internal/webhook/routes.go:40-41`):
```go
r.With(middleware.PermissionMiddleware([]string{"client:update"}), middleware.RequireStepUp).
    Put("/{client_uuid}", ClientHandler.Update)
// webhook/routes.go
r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:update"})).
    Put("/{webhook_endpoint_uuid}", webhookEndpointHandler.Update)
```
`docs/features/clients.md:174` says "every mutating client route requires `RequireStepUp`", but `internal/client/routes.go:43-44` (`POST /clients`) has none.

gRPC tenant boundary: client checks the caller's tenant, user does not (`internal/client/handler_client_grpc.go:580-591` vs `internal/user/handler_user_grpc.go:336-346`):
```go
result, err := h.tenantResolver.GetByUUID(ctx, parsed)          // client
...
if err := h.assertCallerMayActOnTenant(ctx, result.TenantID); err != nil {
// user — same function name, no boundary check
result, err := h.tenantResolver.GetByUUID(ctx, parsed)
if err != nil { return nil, apperror.ToGRPCError(err) }
return result, nil
```
The code documents the pattern of misses (`internal/user/handler_user_grpc.go:455-458`, `internal/iam/handler_service_grpc.go:254-257`):
```go
// … The iam and client lanes were hardened against exactly this; this lane
// was missed.
// This handler resolves the tenant itself rather than through resolveIAMTenant,
// so the boundary check has to be applied here too — otherwise the service RPCs
// would be the one IAM surface where a caller can still name any tenant.
```
Rate limiting: `mfa` checks *and records* in the service (`internal/mfa/service_mfa.go:80-88`, comment at `:65-68` explains the "reads a counter nothing writes" bug it fixed). `authn` still only checks, and does it in handlers (`internal/authn/handler_forgot_password.go:82`, `handler_email_verification.go:91,190`, `handler_magic_link.go:95,177`, `handler_reset_password.go:128`), which is AUN-002.

## Target pattern
TARGET-ARCHITECTURE R16. REST surfaces declare routes in one table per surface (`{method, path, permission, stepUp, audit}`). Mutating management routes get step-up by default, and the exemptions are an explicit, reviewed list. This copies the shape of `internal/server/grpc_permissions.go`, the reference: one map, default-deny. gRPC gets **one** tenant-boundary interceptor, or one shared `resolveTenant` in a gRPC helper package, used by every tenant-taking RPC. The reference logic is `internal/iam/grpc_helpers.go:79-110`. Credential throttles live in services as one `checkAndRecord` helper, the pattern in `internal/mfa/service_mfa.go:80-88`.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/webhook/routes.go:35,40,44,48,55,58,71` | 7 mutating admin routes, permission only, no step-up | ⬜ Todo |
| 2 | `internal/notifier/routes.go:26,48` | SMTP/SMS credential updates, no step-up | ⬜ Todo |
| 3 | `internal/federation/routes.go:30,33,36` | WIF trust-rule create/update/delete, no step-up (IAM-020) | ⬜ Todo |
| 4 | `internal/event/routes.go:35,50,53,56` | event-route mutations gated by **`webhook-endpoint:*`** permissions, no step-up | ⬜ Todo |
| 5 | `internal/branding/routes.go:24,26,28,30,32,60,62,83,85` | 9 branding/template mutations, no step-up | ⬜ Todo |
| 6 | `internal/secpolicy/routes.go:32,36,40,44` | IP-restriction rules, no step-up (security settings in the same file have it) | ⬜ Todo |
| 7 | `internal/idp/routes.go:122,149,153,157,161,167,175` | IdP test + registration-flow mutations, no step-up (provider CRUD has it) | ⬜ Todo |
| 8 | `internal/iam/routes.go:32,68,119,155,205` | every `*:create` lacks step-up while update/delete have it | ⬜ Todo |
| 9 | `internal/tenant/routes.go:52,119,125,131` | tenant create + tenant-setting writes, no step-up | ⬜ Todo |
| 10 | `internal/client/routes.go:43` | client create, no step-up, contradicting `docs/features/clients.md:174` | ⬜ Todo |
| 11 | `internal/invite/routes.go:41` | invite delete, no step-up (create has it) | ⬜ Todo |
| 12 | `internal/user/routes.go:314,338,342,432,440,445` | admin user create / verify-email / verify-phone / profile writes, no step-up (21 total incl. self-service rows at `:26,65,67,126,226-273,510,518`) | ⬜ Todo |
| 13 | `internal/user/handler_user_grpc.go:336` | `resolveTenant` without caller-tenant assertion (IAM-001/IDP-002) | ⬜ Todo |
| 14 | `internal/user/handler_profile_grpc.go:146` | `resolveTenant` without caller-tenant assertion | ⬜ Todo |
| 15 | `internal/federation/handler_workload_identity_federation_grpc.go:168` | `resolveTenant` without caller-tenant assertion | ⬜ Todo |
| 16 | `internal/client/handler_client_grpc.go:580,600` | own copy of `assertCallerMayActOnTenant` (correct, but a second definition) | ⬜ Todo |
| 17 | `internal/iam/grpc_helpers.go:79,95`, `internal/iam/handler_api_grpc.go:148`, `handler_service_grpc.go:245` | shared helper + two local `resolveTenant` copies | 🟨 Partial |
| 18 | `internal/tenant/handler_tenant_grpc.go:67`, `handler_setting_grpc.go:34` | third style: `grpcAuthorizeTenantManagement` | 🟨 Partial |
| 19 | `internal/user/handler_profile.go:41`, `handler_user_consent.go:139,211`, `handler_user_trusted_device.go:180,231`, `handler_data_erasure.go:92` | REST tenant isolation done in **handlers** via `userRepo.FindByUUID(…,"UserIdentities")`, 6 copies | ⬜ Todo |
| 20 | `internal/authn/handler_forgot_password.go:82`, `handler_email_verification.go:91,190`, `handler_magic_link.go:95,177`, `handler_reset_password.go:128` | throttle **check only**, in handler (AUN-002) | ⬜ Todo |
| 21 | `internal/authn/service_register.go:408`, `service_sms_login.go:102,194` | throttle check only, in service | ⬜ Todo |
| 22 | `internal/user/handler_account.go:53,196,276,318,334,383` + `service_account.go:860,955` | throttle split across handler and service | ⬜ Todo |
| 23 | `internal/mfa/service_mfa.go:80-88` | check + record in service (target) | ✅ Done |

## How to enforce going forward
- A route-inventory test in `internal/server` (`chi.Walk` over the internal and public routers) that fails when a non-GET route under the management surface lacks `RequireStepUp` and audit middleware and is not in `stepUpExemptions`.
- A gRPC test that walks `grpcServicePermissions` and asserts that every method whose request has a `tenant_id` goes through the shared boundary resolver.
- `forbidigo`: `security\.CheckRateLimit` outside `service_*.go`, and a lint/test that each `CheckRateLimit` key has a matching `RecordFailedAttempt` (or use one `CheckAndRecord`).

## Related
AUN-001 (MFA verify lacks the tenant re-bind its siblings have), AUN-002, AUN-003, IAM-001, IAM-020, IDP-002, TEN-010 · ARC-002 (audit), ARC-006 (REST/gRPC parity), ARC-016 (enforcement)

## Fix 2026-11-28
Not touched. Time went to ARC-022.

## Fix 2026-11-28
Commit e90dff8d. The gRPC tenant boundary now has one body: `middleware.GRPCAssertCallerMayActOnTenant` (`platform/middleware/grpc_actor.go`, next to `GRPCActor`). The callers that now use it are `iam.assertCallerMayActOnTenant` (`resolveIAMTenant` and the API/service handlers' resolvers), `client.ClientGRPCHandler.assertCallerMayActOnTenant`, and `server.assertGRPCCallerMayActOnTenant` (user, profile and WIF resolvers). Deleted: the iam and client `callerTenantIsSystem` copies. Messages and codes are unchanged. Rows 13–17 are now one rule; row 18 (tenant management's `grpcAuthorizeTenantManagement`) is a different, membership-based rule and was left as is.
Test: `TestGRPCAssertCallerMayActOnTenant` (8 cases). The existing `TestGRPCTenantBoundary_*`, iam and client boundary tests pass unchanged.

## Fix 2026-11-28 (follow-up)
Commit b5081543.
- `RequireStepUp` added to every mutating management route that lacked it: webhook delete, status and replay; SMTP and SMS credential updates; event-route and tenant event-type writes; branding create/update/restore/activate/delete and email/SMS template writes; IdP test-connection and every registration-flow write (incl. role assignment); tenant create; invite revoke; admin user create and admin profile create/update/delete. Also found by the new test and fixed: `POST /oauth/signing-keys/rotate`, `/{kid}/retire`, `/{kid}/compromise` had no step-up.
- One declared policy: `internal/server/stepup_inventory_test.go` `TestManagementMutationsRequireStepUp` walks the internal router (`chi.Walk`, reading `With` chains through `chi.ChainHandler`) and fails on any POST/PUT/PATCH/DELETE that does not chain `RequireStepUp` and is not in `stepUpExemptions`, each with its reason: the iam `*:create` rows (a new row grants nothing until wired; kept deliberately, per the comment in `iam/routes.go`), first-run setup, the step-up/passkey ceremony itself, PDP `authorize`, `introspect`, DCR `register`, and forgetting one's own trusted device. A stale exemption also fails. Self-service `/account` and profile routes are on the public listener and are not covered by this walk.
- Proof: with `internal/notifier/routes.go` from HEAD (overlay) the test fails, naming `PUT /api/v1/email-config/` and `PUT /api/v1/sms-config/`.
- Behaviour change: the console must complete a step-up before these writes (the same 403 step-up flow it already handles for client and role edits). Not checked in the console.
- No DB change. Packages: webhook, notifier, event, branding, idp, tenant, invite, user, oauth, server pass.
