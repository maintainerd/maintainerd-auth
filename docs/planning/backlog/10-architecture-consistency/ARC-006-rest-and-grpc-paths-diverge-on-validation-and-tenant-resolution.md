# ARC-006: REST and gRPC paths to the same service diverge on validation, tenant resolution, helpers and error mapping

| Field | Value |
|---|---|
| Status | ✅ Done (the tenant and tenant-setting gRPC handlers keep their membership-based tenant-management rule, which is a different, stricter rule — see ARC-001 row 18) |
| Type | Consistency · Security-relevant design |
| Severity | High |
| Confidence | Confirmed (re-audit 2026-11-28: `SetUserStatus` checked — the service does not re-validate the status enum) |
| Component | `internal/*/handler_*_grpc.go` (14 files), `internal/platform/apperror/grpc.go`, `internal/platform/response/response.go` |

## Summary
Every gRPC handler correctly calls the same service as its REST twin, and none touches a repository. Keep that. What the two transports do *before and after* the service call is decided per file, in at least three styles:
1. gRPC builds the REST DTO and calls `Validate()` (iam, client, tenant, setup).
2. The service validates its input, so both transports get it for free (federation, mfa).
3. gRPC passes raw proto fields straight to the service and skips validation (user `CreateUser`/`UpdateUser`).

So user creation over gRPC accepts what REST rejects: username length, email/phone format, the status enum. Tenant resolution is re-implemented 9 times, with and without the caller-tenant boundary (ARC-001). The two error mappers also disagree. A unique-index race returns 409 over REST but `INTERNAL` over gRPC, and gRPC returns `InternalError.Reason` to the caller where REST returns a fallback message.

## Evidence
REST validates, gRPC does not, then both call the same service (`internal/user/handler_user.go:272-284` vs `internal/user/handler_user_grpc.go:81-92`):
```go
var req UserCreateRequestDTO                                    // REST
if err := json.NewDecoder(r.Body).Decode(&req); err != nil { … }
if err := req.Validate(); err != nil { resp.ValidationError(w, err); return }
user, err := h.userService.Create(r.Context(), req.Username, req.Email, req.Phone, req.Password, req.Status, …)
// gRPC
metadata := structToJSON(req.GetMetadata())
result, err := h.userService.Create(ctx, req.GetUsername(), optionalEmail(req.GetEmail()), optionalPhone(req.GetPhone()), req.GetPassword(), req.GetStatus(), metadata, …)
```
The skipped rules are in `internal/user/validation_user.go:12-41` (`Length(3, 50)`, `IsValidEmail`, `IsValidPhoneNumber`, `In(StatusActive…)`). `service_user.go:351-557` re-checks none of them except the password policy.

The reference style already exists (`internal/federation/handler_workload_identity_federation_grpc.go:103-106`):
```go
// Validation — https issuer, anchored subject pattern, required audience —
// lives in the service and is shared with the REST path. Duplicating it here
// would give the two transports two chances to disagree about what a safe
// trust rule is.
```
The error mappers disagree (`internal/platform/response/response.go:191-198` vs `internal/platform/apperror/grpc.go:91-99`):
```go
case errors.Is(err, gorm.ErrDuplicatedKey):        // REST → 409
	Error(w, http.StatusConflict, "A record with these values already exists")
// gRPC: no sentinel case; falls to
	return codes.Internal, internalErr.Reason, "INTERNAL"
```

## Target pattern
TARGET-ARCHITECTURE R9 + R11.
- **Rules that must hold for every caller live in the service input** (federation style). DTO `Validate()` stays as the REST shape check. A gRPC handler converts proto → the same `…Input`/DTO and never calls a service with raw proto fields.
- One gRPC helper package (e.g. `internal/server/grpcx` or `platform/grpcutil`) provides `TenantFromRequest` (with the boundary check), `ParseUUID`, `Page`/`PageProto` and `Struct↔map`.
- One `apperror.Classify` is shared by both mappers.

## Checklist
| # | File / package | Current style | Status |
|---|---|---|---|
| 1 | `internal/user/handler_user_grpc.go:81` `CreateUser` | no validation (REST validates) | ⬜ Todo |
| 2 | `internal/user/handler_user_grpc.go:98` `UpdateUser` | no validation (REST `UserUpdateRequestDTO.Validate`) | ⬜ Todo |
| 3 | `internal/user/handler_user_grpc.go:119` `SetUserStatus` | raw status passed through (needs check: service enum check) | ⬜ Todo |
| 4 | `internal/user/handler_user_grpc.go:336`, `handler_profile_grpc.go:146` | own `resolveTenant`, no boundary | ⬜ Todo |
| 5 | `internal/federation/handler_workload_identity_federation_grpc.go:168,180` | own `resolveTenant` + `parseFederationUUID`; service-level validation (reference for validation) | 🟨 Partial |
| 6 | `internal/client/handler_client_grpc.go:48,189,243,580,705,716,723,738` | DTO reuse ✅; own resolver/UUID/paging/optional helpers | 🟨 Partial |
| 7 | `internal/iam/handler_{api,permission,policy,role,service}_grpc.go`, `grpc_helpers.go` | DTO reuse ✅ + shared `resolveIAMTenant` ✅; two local `resolveTenant` copies (`handler_api_grpc.go:148,166`, `handler_service_grpc.go:245,263`) | 🟨 Partial |
| 8 | `internal/tenant/handler_tenant_grpc.go:67,155-376,433,524`, `handler_setting_grpc.go:34,62` | DTO reuse ✅; third tenant-authz style; own UUID parser | 🟨 Partial |
| 9 | `internal/setup/handler_setup_grpc.go:112,161` | DTO reuse ✅; own `optionalString` | 🟨 Partial |
| 10 | `internal/iam/handler_authorization_grpc.go` | builds `status.Error` by hand (4×) instead of `apperror` | ⬜ Todo |
| 11 | `internal/oauth/handler_introspect_grpc.go` | no `ToGRPCError` (see OAU-012/IAM-006) | ⬜ Todo |
| 12 | `internal/platform/apperror/grpc.go:57-99` vs `internal/platform/response/response.go:152-207` | two classifiers; gorm sentinels REST-only; `Reason` exposed over gRPC | ⬜ Todo |

## How to enforce going forward
- Parity test: for each `*_grpc.go` mutating RPC, feed the invalid fixtures from the REST `validation_*_test.go` table and assert `InvalidArgument`.
- `tests/arch`: no method named `resolveTenant`/`parse*UUID` may be defined outside the gRPC helper package.
- Table test asserting `Classify` gives the same kind for every error through both mappers.

## Related
IAM-001, IDP-002, TEN-010 (gRPC UpdateTenant bypasses the REST step-up gate), OAU-012, IAM-006, ARC-001, ARC-005, ARC-007

## Re-audit 2026-11-28
- `SetUserStatus` open check resolved: `internal/user/handler_user_grpc.go:119-132` passes `req.GetStatus()` straight to `userService.SetStatus` (`internal/user/service_user.go:819`), which only checks tenant access and writes `txUserRepo.SetStatus(userUUID, status)`; the enum is checked only by the REST DTO (`internal/user/validation_user.go:70`, `UserSetStatusRequestDTO.Validate`). So gRPC can set any status string. Checklist item 3 is confirmed.
- Same drift inside REST alone, for one field: a phone number is checked three different ways. `user/validation_account.go:84-95` uses `validateAccountPhoneNumber`; `authn/validation_sms_login.go:9-18` uses `Length(1,20)`; MFA SMS enrolment has no `validation_*.go` and the service only checks non-empty (`internal/mfa/service_mfa.go:1168-1170`; email OTP likewise `:1367-1369`). `platform/valid.IsValidPhoneNumber` exists for this. Target: same as style 2 above, with the shared field rule from `platform/valid`. Preserves every phone number that is valid today.

## Fix 2026-11-28
Not changed. The smallest fix is to build `UserCreateRequestDTO`/`UserUpdateRequestDTO` in `handler_user_grpc.go` and call `Validate()`, as iam does. However, the DTO makes `status` required, and existing gRPC callers and tests (`handler_user_grpc_test.go:522,663`) send no status. The step would therefore reject requests that work today. Someone must first decide whether gRPC `status` gets a default or becomes required.

## Fix 2026-11-28
Commit c1fc717e.
- `handler_user_grpc.go`: `CreateUser` and `UpdateUser` build `UserCreateRequestDTO`/`UserUpdateRequestDTO` and call `Validate()` before the service, answering `InvalidArgument`. Per the lead's decision, an omitted status still passes (`grpcStatusToValidate` validates a copy with `active` in its place; the service still gets `""`, as today). A sent status must be in the enum. `SetUserStatus` validates through `UserSetStatusRequestDTO` (status required, enum).
- Behaviour change: gRPC `UpdateUser` now requires `username` (3–50). The service writes `username` unconditionally, so an update without it used to blank the user's username. The three existing tests that sent none now send one.
- Phone/email: the REST unification on `valid.Email`/`valid.Phone` is PLT-030, commit 3ac75570 on branch `worktree-agent-ad2e2409e38f8e4c5` (not yet in this branch's base). The gRPC user path now reuses the DTO rules, which use the same `valid.IsValidEmail`/`valid.IsValidPhoneNumber`. Nothing was duplicated here, to avoid a conflict with that commit.
- Test: `TestUserGRPCHandler_ValidatesLikeREST`, 10 rejection cases plus "omitted status still accepted". All 10 fail on the old handler (overlay).
- Packages: user and tests/arch pass.

## Fix 2026-12-05
Commit 3df241dd. Rows 1–3 were done by c1fc717e; row 12 (one `apperror.Classify`) was done under ARC-007. This pass:
- Rows 5, 6, 7, 8, 9 (helpers): new `internal/platform/grpcutil` with `ParseUUID`, `ParseUUIDs`, `OptionalString`, `Pagination`, `PageProto`. The copies in user (`grpcUUID`, `optionalStr/Email/Phone`, `grpcPagination`, `grpcPageProto`), client (`parseUUID`, `optionalStr`, `grpcPagination`, `grpcPageProto`), tenant (`parseGRPCUUID`, `paginationDTO`, `tenantPageProto`, `optionalString`), iam (`iamParseUUID`, `parseIAMUUIDs`, `iamPaginationDTO`, `iamPageProto`, `iamOptionalString`), setup (`optionalString`) and federation (`parseFederationUUID` and the inline tenant parse) are deleted.
- **Behaviour change:** ClientService list RPCs without a page size returned 10 rows; they now default to `pagination.DefaultPageSize` (20), like REST and every other gRPC list. Pinned by `TestClientGRPCHandler…/list without pagination uses the REST default page size` (fails on the old 10).
- Federation gRPC: an empty or malformed `tenant_id` / federation id now reads "Tenant UUID is required" / "Invalid Tenant UUID" like every other service (same `InvalidArgument` code; the old text was "tenant_uuid is not a valid UUID").
- Row 10: iam gRPC `Authorize` builds its errors through `apperror` (`NewUnauthorized`, `NewForbidden`, `NewValidation`, the shared `errDecisionUnavailable`); codes and texts unchanged.
- Row 11: **behaviour change** — `apperror.Classify` now classifies `*OAuthError` by its HTTP status (4xx → its class with "code: description"; 503 → Unavailable; other 5xx → generic internal, description never sent). The gRPC introspection handler returns that error instead of `Active:false`, so `invalid_client` is `Unauthenticated` and a server fault is `Internal`, as the REST endpoint answers. An unknown or foreign token is still `Active:false` (the service returns that without an error). Pinned by `TestOAuthIntrospectionGRPCHandler_RPCS` ("client authentication failure", "server error") and new `TestToGRPCError` OAuth cases.
- Left: rows 4–7 "own `resolveTenant`" — the boundary rule itself is already one (`middleware.GRPCAssertCallerMayActOnTenant`, pinned for every tenant-taking RPC by `TestGRPCTenantBoundary_ForeignTenantRefusedOnEveryMethod`), but it is applied in three places (iam/client handlers, the server adapters for user/profile/federation). A generic `grpcutil.ResolveTenant` is the next step. REST still caps an oversized `limit` at 100 while gRPC refuses it with `InvalidArgument` (pagination DTO validation); not changed.

**Tests:** new `tests/arch` rule `TestGRPCHandlersUseTheSharedHelpers` (no `*_grpc.go`/`grpc_helpers.go` may define a UUID/paging/optional-string helper; allow-list empty). `TestResponsesDoNotEchoErrorText` allow-list shrank by `internal/iam/handler_authorization_grpc.go` (the MRN parse detail now travels in an `apperror.NewValidation`, the same way `service_policy.go` reports MRN pattern errors). Unit: platform/grpcutil (new), platform/apperror, user, client, tenant, iam, setup, federation, oauth, server, tests/arch.

**DB:** none

## Fix 2026-12-05
Commit 3714b342 (branch `arc-group-1`). Rows 4–7 "own `resolveTenant`" are done.
- New `grpcutil.ResolveTenant(ctx, tenant_id, lookup, tenantID)`: parse the UUID, look the tenant up, then apply `middleware.GRPCAssertCallerMayActOnTenant`. It is the one gRPC tenant resolver, with the boundary always on.
- Deleted: `UserGRPCHandler.resolveTenant`, `UserProfileGRPCHandler.resolveTenant`, `WorkloadIdentityFederationGRPCHandler.resolveTenant`, `ClientGRPCHandler.resolveTenant` and `.assertCallerMayActOnTenant`, `APIGRPCHandler.resolveTenant`/`resolveTenantAndUUID`, `ServiceGRPCHandler.resolveTenant`/`resolveTenantAndUUID`. iam's `resolveIAMTenant` now delegates to `grpcutil.ResolveTenant`; the api/service handlers use it like the other iam handlers.
- The boundary moved out of the server adapters (`userTenantResolver`, `federationTenantResolver` in `internal/server/grpc.go`), which now only map the tenant service. Every handler gets the check from the same function instead of from three places.
- Behaviour: unchanged. `TestGRPCTenantBoundary_ForeignTenantRefusedOnEveryMethod` still refuses a foreign tenant on every tenant-taking RPC with `NotFound`.
- Not changed: `tenant/handler_tenant_grpc.go` and `handler_setting_grpc.go` resolve the target through `authorizeTenantManagement` (membership plus the cross-tenant rule). That is the tenant-management rule, not this resolver.

**Tests:** new `TestResolveTenant` (platform/grpcutil: own tenant, system tenant, foreign tenant → NotFound, no tenant → PermissionDenied, malformed id never reaches the lookup, lookup errors mapped). It replaces `TestGRPCTenantBoundary_Resolvers` (server) and the source-grep `TestEveryIAMGRPCTenantEntryPointChecksTheBoundary` (iam). `tests/arch` `TestGRPCHandlersUseTheSharedHelpers` now also forbids a `resolveTenant`/`resolveTenantAndUUID` in any gRPC handler file (allow-list stays empty). The user and profile gRPC unit tests now carry a tenant-bound caller, as the interceptor provides. Unit: platform/grpcutil, user, client, iam, federation, server, tests/arch.

**DB:** none
