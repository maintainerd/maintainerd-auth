# IAM-002: Attaching a policy to a service skips the "you cannot grant what you do not hold" rule and ignores is_system, so admins can mint over-privileged machine principals or disable the control principal

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | High |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/iam/service_service.go` (AssignPolicy/RemovePolicy/Update/Delete), `internal/iam/service_policy.go`, `internal/setup/service_setup.go` (RegisterControlService), `internal/server/grpc_interceptors.go` |
| Standard | NIST SP 800-53 AC-6(1)/(10) (least privilege, prohibit privilege escalation); OWASP ASVS 4.0.3 V4.1.3 |

## Summary
The codebase applies a containment rule to role→permission, client→permission and user→role grants: an actor cannot grant something they do not hold (`shared.FirstUnheldElevatedPermission`). The service→policy edge has no such rule. Yet that edge is what decides every permission-gated gRPC call for a machine principal. `AssignPolicy` and `RemovePolicy` also never look at `is_system` on the service or the policy. The orchestrator's control service is itself created with `IsSystem: false`. Any admin who holds `service:policy:assign` can therefore give a machine principal more authority than they have themselves, including the setup-installed control policy. Any admin who holds `service:update` or `service:policy:remove` can rename the control principal or strip its policy.

## Evidence
No containment and no is_system check. `internal/iam/service_service.go:515-535`
```go
service, err := txServiceRepo.FindByUUID(serviceUUID)
...
if service.TenantID != tenantID { ... }
policy, err := txPolicyRepo.FindByUUIDAndTenantID(policyUUID, tenantID)
...
existing, err := txServicePolicyRepo.FindByServiceAndPolicy(service.ServiceID, policy.PolicyID)
```
`RemovePolicy` (`:598-631`) has the same shape. Compare the role path, which checks both. `internal/iam/service_role.go:798-823`
```go
if role.IsSystem { return apperror.NewValidation("system role is not allowed to be updated") }
...
if err := s.assertNoPrivilegeEscalation(actorUser.UserID, role.TenantID, permissions); err != nil {
```
The control policy is `is_system` and allows broad actions on `Resource:["*"]` (`internal/setup/service_setup_provision.go:946-967`). The control **service** is created mutable. `internal/setup/service_setup.go:568-577`
```go
service = &Service{ ... Name: req.Name, ... Status: shared.StatusActive, IsSystem: false, }
```
`serviceService.Update` refuses only `service.IsSystem` (`service_service.go:260-262`). Renaming the control service is therefore allowed. The PDP resolves principals **by name at decision time** (`service_policy_bundle.go:61`), so renaming "core" denies every live core token. Re-creating "core" with a different policy re-binds those same tokens.

The system-tenant caller is cross-tenant by design on gRPC (`internal/iam/grpc_helpers.go:102-114`). A system-tenant machine principal holding the control policy can therefore act on **every** tenant.

How the attack works, inside the system tenant:
1. An "IAM operator" holds `service:create`, `client:create` and `service:policy:assign`, but not `tenant:*` or `client:secret:*`.
2. They create a service S and an m2m client bound to S (allowed: `internal/client/service_binding.go`).
3. They attach the control policy, or author their own `{"action":["tenant:*","client:*"],"resource":["*"]}` (the system tenant may use `*`), to S. Step-up is the only extra gate.
4. A client_credentials token for S now passes the gRPC PDP for tenant, client and secret-rotation provisioning in every tenant. The operator never held those permissions.

## Impact / failure scenario
Privilege escalation from "can manage IAM wiring" to "control plane over all tenants" for a machine credential the attacker owns. Using the escalated token on the control plane requires network reach to gRPC and, with `CONTROL_PLANE_ENABLED`, a client certificate from the deployment CA. Separately, any holder of `service:update` or `service:policy:remove` can silently disable or re-point the orchestrator's principal (availability and integrity of the ecosystem).

## Root cause
Policies were added as the machine-principal authorization model after the containment rule was written for role/permission edges. The rule was never extended to policy authorship or attachment. `is_system` protects rows but not edges, and setup does not mark the control service as system.

## Recommended fix
- `AssignPolicy`: refuse if the service **or** the policy is `is_system` unless the caller is the setup/bootstrap path. Do the same in `RemovePolicy`.
- Containment for policies: when attaching (and when updating an attached policy's document), require that every `action` in an allow statement is held by the human actor (`EffectivePermissionNames`) or is narrower than one they hold. For a service actor, require that the policy is a subset of the actor's own bundle (AWS's `iam:PassRole` / permission-boundary idea). Wildcard actions should require the literal `*` grant.
- Mark the setup-registered control service `IsSystem: true`, or add a dedicated `is_control` flag. Refuse rename, deactivate and delete of it outside setup.
- Consider binding live tokens to the service **UUID** rather than the name (see IAM-016).

## Acceptance criteria
- [ ] An actor lacking `tenant:delete` cannot attach a policy that allows `tenant:delete`.
- [ ] System policies cannot be attached to or detached from services through REST or gRPC.
- [ ] The control service cannot be renamed, deactivated or deleted outside setup.
- [ ] Policy-document updates on attached policies run the same containment check.

## Tests to add
- `service_service_test.go`: AssignPolicy with is_system policy → validation error. AssignPolicy where the actor lacks an action in the document → forbidden.
- `service_setup_test.go`: RegisterControlService creates an immutable service.
- REST and gRPC handler tests for the new refusals.

## Related
IAM-003 (bare-name containment), IAM-013 (action-only gRPC authorization), IAM-016 (principal identified by mutable name). Area 04 (client↔service binding).

## Fix 2026-11-28
- Containment: `serviceService.AssignPolicy` now takes `actorUserID *int64`. For a human actor, every allow action in the policy must be held (`EffectivePermissionNames` + `shared.FirstUnheldElevatedPermission`). A wildcard counts only when the exact pattern is held. The shared parser is `shared.PolicyAllowActions`, and IAM-025 uses the same helper. REST passes the session user. gRPC passes the user, or nil for a service principal: that call is gated by the PDP, which is how Core's steward attaches catalog policies.
- `policyService.Update`: a human who changes the document of a policy attached to any service is held to the same check. Unattached drafts are not checked; AssignPolicy checks them when they are attached.
- `RegisterControlService` now creates the control service with `IsSystem: true`, so the existing `Update`/`SetStatusByUUID`/`DeleteByUUID` guards refuse rename, deactivate and delete outside setup.
- Wiring: `iam.SetServiceUserRepository` / `iam.SetPolicyUserRepository` in `internal/app/services.go`. Both fail closed when not wired.
- Deliberately NOT done: a blanket is_system refusal on AssignPolicy/RemovePolicy (acceptance criterion 2). Commit ff16c7ca deliberately removed exactly that guard. The console's assign dialog lists system policies. Core's post-setup steward also attaches policies to setup-created catalog services, which `EnsureResourceAPI` marks `is_system`. Containment closes the escalation instead. Still open: stripping the control policy via `RemovePolicy` is possible for a holder of `service:policy:remove`. Reactivating an inactive attached policy via `SetStatusByUUID` is not contained.
- Tests: `TestServiceService_AssignPolicy_Containment`, `TestPolicyService_Update_AttachedPolicyContainment`, `TestServiceHandler_AssignPolicy_NoUser`, `TestPolicyAllowActions`, and a `RegisterControlService` IsSystem assertion. The containment tests fail with the check removed (overlay).

## Fix 2026-11-28 (reactivation)
Commit 1e412e84 (branch worktree-agent-a250924dc7d05dd8a). `policyService.SetStatusByUUID` now takes `actorUserID *int64`. Reactivating an inactive policy that is attached to a service runs the AssignPolicy containment rule (`assertPolicyWithinActorAuthority`) for a human actor. `Update` runs the same check when it reactivates (status inactive → active), not only when the document changes. The shared helper is `assertAttachedPolicyWithinActorAuthority`. REST passes the session user. gRPC passes the delegated user when present, otherwise nil (a service principal stays gated by the PDP, as on AssignPolicy).
- Test: `TestPolicyService_SetStatus_ReactivationContainment`. It fails with the check removed (overlay).
- Not done: refusing `RemovePolicy` of the control policy. I tried refusing a system policy on a system service, but commit ff16c7ca and `TestServiceService_PolicyMutations_AllowSystemPoliciesOnSystemServices` deliberately allow that edit, and the control policy's name is configurable, so nothing reliably identifies it. Needs an owner decision (an `is_control` flag, or accept that `service:policy:remove` can disable the orchestrator).

## Fix 2026-11-28
Owner decision implemented in commit 80b5a3f9: humans cannot detach policies from `is_system` services; only setup and system principals can. This overrides the ff16c7ca allowance for detach only.
- `serviceService.RemovePolicy` now takes `actorUserID *int64` (same shape as `AssignPolicy`). A non-nil actor on an `is_system` service gets 403 `policies cannot be removed from a system service` before anything is read or deleted. REST (`DELETE /services/{uuid}/policies/{uuid}`) now requires the session user and passes it (401 without one). gRPC `RemoveServicePolicy` uses `middleware.GRPCActorOrService`: a delegated user is refused on system services, a service principal (nil actor) stays gated by the PDP and the step-up list.
- Preserved: Core's steward only calls `AssignServicePolicy` (grepped `../maintainerd/internal/authctrl/applier.go`), which is unchanged, as is the human attach path under containment. Detaching from regular services is unchanged. The control service is `IsSystem: true` since the earlier fix, so this closes "strip the control policy via RemovePolicy".
- Tests: `TestServiceService_RemovePolicy_HumanRefusedOnSystemService` (fails with the guard disabled, proved by `-overlay`), `TestServiceHandler_RemovePolicy_NoUser`; `TestServiceService_PolicyMutations_AllowSystemPoliciesOnSystemServices` keeps the system-principal remove case.
- Docs: `docs/features/iam-authorization.md`.
- Follow-up outside this repo: the console may still show a detach button on system services; it now gets a 403.
