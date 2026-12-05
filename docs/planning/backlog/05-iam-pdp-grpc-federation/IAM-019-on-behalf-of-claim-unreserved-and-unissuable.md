# IAM-019: `on_behalf_of` grants a human actor on gRPC, but it is not a reserved claim and nothing legitimately issues it; only a WIF attribute mapping can write it

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Ecosystem |
| Component | `internal/platform/jwt/reserved_claims.go`, `internal/federation/service_workload_exchange.go` (buildExtraClaims), `internal/federation/validation_workload_identity_federation.go`, `internal/server/grpc_interceptors.go`, `internal/server/grpc_permissions.go` |
| Standard | RFC 8693 §4.1 (`act` for delegation); OWASP ASVS 4.0.3 V3.5.3 |

## Summary
The gRPC interceptor resolves `on_behalf_of` from the verified token into a full user principal. That user then becomes the actor for audit and for the tenant/escalation guards. The design comment says this is safe because "a caller can only assert an actor the issuer minted into its own token". In reality:
(a) No issuance path in the codebase mints `on_behalf_of`, so the 7 actor-required RPCs cannot succeed. The 9 step-up RPCs need `acr=2`, which client_credentials tokens never carry. Together that makes at least 14 distinct gRPC methods unreachable by any real token, plus the user-write handlers that call `userGRPCActor`.
(b) `on_behalf_of` is missing from `reservedClaims`, so a WIF `attribute_mapping` may write it from any external claim. Today WIF tokens lack `svc`, so permission-gated methods still deny. But the first change that gives WIF tokens a service identity (IAM-021) turns this into "any external IdP claim selects the acting human".

## Evidence
The actor comes from the claim. `internal/server/grpc_interceptors.go:559-563` and `:362-384` (resolves the user, checks tenant and active status, then `auth.User = resolved.User`).
Not reserved. `internal/platform/jwt/reserved_claims.go:17-36` lists `act`, `svc`, `sub_type` and others, but **not** `on_behalf_of`.
WIF mapping honours any non-reserved destination. `internal/federation/service_workload_exchange.go:656-662`
```go
for externalKey, internalKey := range mapping {
    if internalKey == "" || jwt.IsReservedClaim(internalKey) { continue }
    if v := lookupClaim(claims, externalKey); v != nil { extra[internalKey] = v }
}
```
Validation only blocks reserved names (`validation_workload_identity_federation.go:153-157`). `on_behalf_of` matches `^[a-z][a-z0-9_]{0,63}$`.
No issuer: `grep on_behalf_of` over non-test Go finds only the interceptor and comments. Service tokens never carry `acr` (`service_token.go:624-626`, options without ACR), yet `grpcStepUpMethods` require it (`grpc_permissions.go:136-146`, `grpc_interceptors.go:273-275`). Tests synthesise `ACR: jwt.ACRLevel2` service tokens (`grpc_interceptors_test.go:287`) that production can never produce. plan/15-rules-and-decisions.md:74 records part (a) as OPEN for tenant delete. plan/auth/README.md:193 nevertheless marks "signed `on_behalf_of`" as shipped.

## Impact / failure scenario
(a) Core cannot delete or suspend tenants, rotate or read client secrets, set user status, delete users, force password change, or assign or remove user roles over gRPC. These are dead RPCs that the docs advertise.
(b) Latent impersonation: a tenant admin maps `actor` (GitHub username) or any custom claim to `on_behalf_of`. Once WIF tokens can pass the PDP, a workload acts as an arbitrary admin of the tenant, bypassing step-up.

## Root cause
The delegation design was implemented on the consumer side only. The reserved-claim list was not updated for the new authorization-bearing claim.

## Recommended fix
- Add `on_behalf_of` (and any future authorization-bearing claim) to `reservedClaims`, and refuse it in `attributeMappingRule`.
- Decide the delegation story: mint `on_behalf_of` only through RFC 8693 token exchange where the **user's** fresh `acr=2` token is the `subject_token` and the service is the `actor_token`. Carry `act` and the user's `acr` and `auth_time`, and consume that on gRPC. Otherwise remove the unreachable code paths and the misleading plan checkbox.

## Acceptance criteria
- [ ] `on_behalf_of` cannot be produced by any client- or federation-configured mapping.
- [ ] Either a documented, tested issuance path for delegated control-plane calls exists, or the unreachable RPCs are removed or marked unimplemented.

## Tests to add
- `reserved_claims_test.go`: `on_behalf_of` is reserved.
- `validation_workload_identity_federation_test.go`: mapping onto `on_behalf_of` → error.
- An end-to-end test minting the delegated token through the real issuer and calling `AssignUserRoles`.

## Related
IAM-021, IAM-002. Area 01 (claim minting), area 08 (core's tenant lifecycle open item).

## Re-audit 2026-11-28 (area 05)
Re-confirmed: no non-test code sets `on_behalf_of`; `internal/platform/jwt/reserved_claims.go:17-35` still omits it; WIF `attribute_mapping` validation (`internal/federation/validation_workload_identity_federation.go:153-161`) only blocks reserved names and the claim-name pattern accepts `on_behalf_of`. Client `claim_mappers` do not reach this path (they go only into ID tokens, `internal/oauth/service_token.go:1229-1238`, and gRPC accepts access tokens only), so WIF is the single source.
Extra detail: the two transports disagree about which mutations need step-up. REST gates API, permission, policy, role-permission and service-policy edits with `RequireStepUp` (`internal/iam/routes.go:39-46,77-86,126-133,158-176,212-229`); `grpcStepUpMethods` (`internal/server/grpc_permissions.go:118-128`) lists none of those, only tenant/client-secret/user methods. Whatever is decided for issuing step-up-capable service tokens should also align the two lists.

## Fix 2026-11-28
- `on_behalf_of` added to `jwt.reservedClaims`, so WIF `attribute_mapping` validation refuses it (it already rejects any reserved name) and `buildExtraClaims` drops it at mint time. Client `claim_mappers` were already sanitized by the same list.
- Tests: `TestIsReservedClaim` gains `on_behalf_of` (failed before the fix); `TestAttributeMappingValidation/rejects_a_reserved_destination_claim` gains `on_behalf_of`.
- Open, needs the owner: (1) an issuance path for delegated control-plane tokens (RFC 8693 exchange with the user's fresh acr=2 token as subject_token, carrying `on_behalf_of`, `acr`, `auth_time`), or removing the 14 RPCs no real token can reach; (2) aligning `grpcStepUpMethods` with REST's `RequireStepUp` routes. Not done here because adding REST's gated IAM edits (e.g. `AddRolePermissions`) to the gRPC step-up list would break Core's role wiring, which runs with a plain client_credentials token. Core calls none of the currently step-up/actor-gated RPCs (grepped `../maintainerd`).

---

## Fix 2026-11-28 (step-up alignment)
Commit 7d55c9ac. `grpcStepUpMethods` now also gates UpdateService, SetServiceStatus, DeleteService, RemoveServicePolicy, UpdateAPI, SetAPIStatus, DeleteAPI, UpdatePermission, SetPermissionStatus, DeletePermission, UpdatePolicy, SetPolicyStatus, DeletePolicy, SetRoleStatus and DeleteRole, the gRPC twins of REST's `RequireStepUp` IAM routes. Deliberately not gated, though REST gates them: AssignServicePolicy (Core's steward attaches catalog policies) and UpdateRole / AddRolePermissions / RemoveRolePermission (the orchestrator's role wiring). Both run with client_credentials tokens, which never carry acr=2. Core's calls (CreateService/API/Permission/Policy/Client, AssignServicePolicy, setup RPCs) were grepped in `../maintainerd` and are unaffected.
- Test: `TestGRPCStepUp_AlignedWithRESTIAMEdits` (asserts both the gated and the deliberately ungated sets). `grpc_onbehalfof_test.go`'s actor-gate probe moved from SetRoleStatus (now answered by step-up first) to AddTenantMember.
- Open (owner): issuing delegated tokens (RFC 8693 with the user's fresh acr=2 token), or removing the RPCs no real token can reach.

## Fix 2026-11-28
Owner decision implemented in commit 1ef72828: delegation is RFC 8693 token exchange, and the custom `on_behalf_of` path is retired.
- Issuance (`internal/oauth/service_token_exchange.go`): the existing token-exchange grant already verified `actor_token` and bound it to the authenticated client. With an `actor_token` (delegation) it now requires the `subject_token` to resolve to an **active user** (`FindBySubAndClientID(sub, subject client_id)`), and mints `sub` = the user's tenant-wide UUID (the subject's `sub` is pairwise to the client the user signed in to, so it would resolve to nobody at the actor), `act = {"sub": <actor client_id>}`, `svc` = the actor token's service, and carries the user's `acr`, `amr`, `sid` and now `auth_time` (so step-up freshness is the user's). Scope stays a subset of the subject's, TTL never outlives the subject token. Exchanges without an actor (impersonation) are unchanged.
- Consumption (`internal/server/grpc_interceptors.go`): the delegating user is read only from a token carrying `act`; `act.sub` must equal the presenting `client_id` (else `Unauthenticated`; this also stops a WIF `act`, which names an external subject). `sub` is resolved to the user with the same tenant-boundary and active checks the `on_behalf_of` path had. A delegated call is bounded by the user: after the PDP allows the actor service, the user must hold the method's permission (`middleware.UserHasPermission`), else `PermissionDenied`. A token still carrying `on_behalf_of` gets no human actor. `on_behalf_of` stays in `jwt.reservedClaims`.
- PDP: `JWTClaims.Actor` (act.sub) is parsed on both transports. gRPC `Authorize` answers allow only when the actor's policy allows AND the delegating user holds the action. The REST `/authorize` route and both policy-bundle routes (REST and `GetMyPolicyBundle`) refuse delegated tokens, because they cannot resolve the user and a bundle cannot express the intersection.
- Preserved: plain client_credentials service tokens (Core's steward, role wiring, AssignServicePolicy) behave exactly as before; Core does not call any actor-required RPC today (grepped `../maintainerd`). The 14 actor/step-up RPCs are now reachable with a delegated token minted from the user's fresh acr=2 token.
- Tests: `TestOAuthTokenExchangeService_ActorToken` (act/sub/svc/acr/auth_time on the delegated token; a non-user or inactive subject cannot delegate), `TestGRPCAuthContext_Delegation`, `TestGRPCInterceptors_AuthContextAndActorGate` (act read off the signed token, act naming another client refused, legacy on_behalf_of ignored, metadata header ignored, delegated call bounded by the user's permissions), `TestAuthorizationGRPCHandler_Authorize_DelegatedTokenBoundedByUser`, `TestAuthorization_DelegatedTokenRefusedWhereUserIsNotResolved`, `TestBuildJWTClaims_Actor`. The exchange and interceptor tests fail with the fix removed (`-overlay`).
- Docs: `docs/features/oauth2-oidc.md` (delegation), `docs/features/grpc.md` (step 11 and the security summary).
- Open / notes: (1) a DPoP-bound user token stays DPoP-bound through the exchange, and gRPC refuses DPoP tokens, so delegation over gRPC needs a bearer user token. (2) gRPC does not check sessions, so a delegated token outlives a user logout until it expires (TTL is capped by the subject token's). (3) `plan/auth/README.md` still says "signed `on_behalf_of`"; it lives outside this repo. (4) Core needs a client change to call the actor-required RPCs: exchange the user's token at `/oauth/token` with its own token as actor_token.
