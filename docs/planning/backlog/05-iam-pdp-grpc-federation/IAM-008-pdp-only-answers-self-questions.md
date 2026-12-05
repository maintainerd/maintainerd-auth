# IAM-008: The PDP can only answer "may I (the calling service) do Y on Z?", never "may principal X do Y on Z?", and users are never policy principals

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/iam/service_policy_bundle.go`, `internal/iam/handler_authorization.go`, `internal/iam/handler_authorization_grpc.go`, `internal/iam/handler_service_grpc.go` (GetMyPolicyBundle), `internal/iam/model_service_policy.go` |
| Standard | plan/09-resource-identity-and-policy.md "The policy shape" and decisions 6/11; plan/03 "Service-to-service auth"; AWS IAM / Cognito Verified Permissions / OPA PDP model |

## Summary
The owner wants another service, on any host, to ask maintainerd "is principal X allowed action Y on resource Z". The implementation answers only for the **caller itself**. The principal is always derived from the caller's token. Policies attach only to services, so users, roles and groups are never policy principals. A callee can fetch only its *own* bundle (`/me`). Plan 03 says "the callee authorizes it via the same policy-bundle path", which no service can implement today. A resource server can neither evaluate its caller's policies locally nor ask auth to do it.

## Evidence
The principal comes from the caller token. Nothing in the request can name another principal. `internal/iam/handler_authorization_grpc.go:31-38, 58-63`
```go
claims := middleware.JWTClaimsFromContext(ctx)
...
principal := authorizationPrincipal(claims)
...
decision := h.authorizationService.Authorize(ctx, AuthzRequest{
    Principal: principal, Action: req.GetAction(), Resource: req.GetResource(), TenantID: tenantID,
})
```
Bundles resolve only for a service row. `internal/iam/service_policy_bundle.go:61-69`
```go
service, err := s.serviceRepo.FindByNameAndTenantID(identity.ServiceName, identity.TenantID)
...
policies, err := s.servicePolicyRepo.FindPoliciesByServiceID(service.ServiceID)
```
The only policy attachment is `service_policies(service_id, policy_id)` (`model_service_policy.go:9-17`). There is no user, role or client attachment. `GetMyPolicyBundle` serves only the caller's own bundle (`handler_service_grpc.go:26-44`).

The plan requires the opposite. plan/09:99-101: "principal — a user, a role, or a service ... Service-to-service and user-facing authorization collapse into one evaluation path." plan/03:86-89: "the callee authorizes it via the same policy-bundle path." The feature doc concedes the gap (`docs/features/iam-authorization.md:129`: "resource policies ... not implemented").

## Impact / failure scenario
- (b) in the owner's expectation is unmet. A storage service receiving a call from billing cannot learn whether billing may `storage:DeleteObject` on `mrn:storage:acme::bucket/x`. It can only learn what storage itself may do, which is useless for enforcement.
- End-user authorization falls back to the flat `permissions` claim. MRN, deny-wins and resource-level policy cannot be applied to users.
- Integrators are tempted to call `Authorize` with the subject in `principal`, which is silently ignored (IAM-009).

## Root cause
The PDP was built as a self-check plus bundle distribution for the *calling* service (decide locally), with no delegated-query authorization model. This makes it unsafe to let a caller ask about others, so the capability was removed rather than designed.

## Recommended fix (design, with trade-offs)
1. **Delegated decision API** (AWS `SimulatePrincipalPolicy` / Cognito Verified Permissions `IsAuthorized` / OPA style): `Authorize{principal: {type, id}, action, resource, context}`. Authorize the *caller* to ask (new permission `iam:authorize:query` scoped to the resources the caller owns, for example its own MRN service segment). Evaluate the *named* principal's effective policies in the principal's tenant.
2. **Principal model**: allow policy attachment to roles (users inherit through `user_roles`) and to clients/services. Evaluate user → roles → policies plus service → policies on one path, as plan 09 decision 6 requires.
3. **Caller-bundle alternative**: let a callee fetch a bundle for principals that called it (bundle keyed by principal, signed, short TTL). This is cheaper to run but leaks policy contents to callees.
- Trade-offs: (1) adds a hot-path dependency on auth (mitigate with decision caching keyed by principal + action + resource + policy version). (3) keeps decisions local but needs bundle authorization and leaks policy. Either is better than today.

## Acceptance criteria
- [ ] A resource server can obtain an allow/deny for a principal other than itself, authorized and audited.
- [ ] Users (through roles) can be policy principals, with explicit deny and MRN semantics identical to services.
- [ ] The decision response includes the policy version and matched statement IDs for audit.

## Tests to add
- Evaluator tests for user→role→policy resolution with deny precedence.
- gRPC/REST tests: caller allowed to query only principals/resources it is entitled to. Cross-tenant query → denied.

## Related
IAM-007 (REST PDP unreachable), IAM-009 (principal field ignored), IAM-013 (action-only gRPC authorization), IAM-021 (WIF tokens have no principal). Area 08 (SDK `authz.Check` contract).

## Fix 2026-11-28 (not done)
Not implemented. It needs a design decision: (a) a delegated decision API with a new `iam:authorize:query` permission scoped to the caller's own MRN service segment, or (b) principal-keyed bundles for callees, plus (c) policy attachment to roles and clients. IAM-009 (commit 1c9843b5) now refuses delegated questions loudly, so nobody relies on the silent self-answer while this is open.

## Fix 2026-11-28
Commit a8e2775c implements the core of the industry-standard answer (AWS `iam:SimulatePrincipalPolicy`, Cognito Verified Permissions `IsAuthorized`): a resource server can ask "may principal X do Y on Z?".
- REST `POST /authorize` and gRPC `Authorize`: a `principal` naming another service of the caller's tenant is answered only when the caller's OWN policy allows `policy:decision:query` on `mrn:auth:<tenant>::service/<name>` (`iam.decisionQueryPrincipal`). Asking is itself a PDP decision, so a policy can scope whom a service may ask about (`mrn:auth:acme::service/billing`, `…::service/*`). Without the grant: 403 / `PermissionDenied`, and the target is never evaluated. The tenant is always the caller's (a body `tenant_id` for another tenant stays 400), delegated (`act`) tokens never ask about others, and each such query is logged (`pdp decision queried for another principal`: caller, principal, action, resource, tenant, allowed).
- `policy:decision:query` is seeded (super-admin holds it, so a human can attach a policy granting it under the IAM-002 containment rule) and listed in `unenforcedByDesign` with its reason (PDP-enforced, not a route guard). This replaces IAM-009's blanket refusal of a named principal.
- Tests: `TestAuthorizationHandler_Authorize/another_principal_needs_policy:decision:query`, `…/an_authorized_query_is_answered_about_the_named_principal`, `…/refuses_a_tenant_in_the_body_that_is_not_the_caller's`, and the query/deny/delegated cases in `TestAuthorizationGRPCHandler_Authorize`. They fail with the grant check disabled (`-overlay`). `TestSeededPermissionsMatchEnforcedPermissions` passes.
- Docs: `docs/features/iam-authorization.md` (direct decision section and security notes).
- DB: new seeded permission row `policy:decision:query` per tenant (seeder only, no schema change). An existing dev DB gets it on the next seed run, or insert it manually.
- Plan for the rest (acceptance criteria 2 and 3):
  1. New table `role_policies(role_policy_id, role_policy_uuid, tenant_id, role_id, policy_id, created_at)` with a new create migration and model in `internal/iam`, plus REST/gRPC attach/detach mirroring `service_policies` (containment and is_system rules from IAM-002 apply).
  2. Principal type in `AuthzRequest` (`service` | `user`): for a user, resolve user → active roles → attached active policies in the user's tenant and evaluate with the same `Evaluate` (deny wins, MRN wall). Query resource for a user: `mrn:auth:<tenant>::user/<uuid>`. Proto: add `principal_type` to `AuthorizeRequest`.
  3. Decision response: add `policy_version` (bundle ETag) and `matched_statement_ids` (statement `sid`, which the policy document schema needs first) to `Decision` and `AuthorizeResponse`.
  4. Write the query audit as an `auth_events` row instead of a log line once the iam authorize handlers get the auth-event service wired.

## Fix 2026-11-28 (follow-up)
Commit 287fac73. The rest of the plan (acceptance criteria 2 and 3), as the lead decided.
- `role_policies` (new create migration `081_create_role_policies_table`, model `iam.RolePolicy`, `iam.RolePolicyRepository`): tenant-consistent composite FKs to roles and policies, `tenant_id` filled from the role by the DAT-001 trigger, unique (role_id, policy_id). Added to the runner's join-table tenant check.
- Attach/detach: `RoleService.AttachPolicy/DetachPolicy`, REST `POST/DELETE /roles/{role_uuid}/policies/{policy_uuid}` with the same guards as role-permission edits (`role:permission:create` / `role:permission:delete` + step-up, so no new seeded permission), system roles refused, both rows in the caller's tenant, idempotent, IAM-002 containment (the acting human must hold every elevated action the policy allows), auth-event logged. Wired by setter (`SetRolePolicyRepositories`) so `NewRoleService` callers are unchanged. Policy edits now also run containment when the policy is attached to a role (`SetPolicyRoleAttachments`).
- User principals: `AuthzRequest.principal_type` (`service` default | `user`). A user principal is its uuid; its documents are the active policies of its ACTIVE roles, for an ACTIVE user, in the question's tenant (`FindPoliciesByUserUUID`), evaluated by the same `Evaluate` (deny wins, MRN wall). Asking about a user needs `policy:decision:query` on `mrn:auth:<tenant>::user/<uuid>` (REST and gRPC). Proto: `AuthorizeRequest.principal_type = 4`.
- Decision detail: statements take an optional `sid` (validated `[A-Za-z0-9_.-]`, at most 128; the strict decoder accepts it). `Decision` and gRPC `AuthorizeResponse` carry `matched_statements` (the deciding deny's sid, or every matching allow's sid; unnamed statements are not listed) and `policy_version` (the version of the evaluated set). The query audit log line includes both.
- Tests: `TestEvaluate_MatchedStatements`, `TestServiceAuthorization_UserPrincipal`, `TestAuthorizationHandler_UserPrincipal`, `TestValidatePolicyDocument_Sid` (iam), real-DB `TestRolePolicies_UserIsAPolicyPrincipal` (attach, containment refusal, cross-tenant refusal, inactive role, detach). They use APIs that did not exist before, so they cannot pass on the old code.
- DB: new table `role_policies` (new create migration 081; a dev DB gets it on the next migrate run).
- Still open: gRPC attach/detach RPCs for role policies (REST only); a role-policy webhook event type; the query audit as an `auth_events` row.
