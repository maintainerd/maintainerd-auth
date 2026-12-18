# IAM-029: The PDP judges a user only on policies attached to their roles, never on the role permissions their tokens carry, so "may this user do X" has two different answers

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/iam/service_policy_bundle.go`, `internal/iam/repository_role_policy.go`, `internal/oauth/service_token.go` |
| Standard | NIST RBAC (INCITS 359); AWS IAM (one evaluation over every attached grant) |
| Found | ADR-0006 gap audit 2026-12-06 |

## Summary
Permissions reach users two ways: RBAC (`role_permissions`, minted into the access token's `permissions` claim for an API audience), and IAM-008's role-attached policy documents. `Authorize` with `principal_type=user` reads only the second. A user whose role grants `storage:object:read` passes a resource server that checks the token, and is denied by the PDP for the same action. "Check a permission" is a core use case (ADR-0006 §2), and it must have one answer.

## Evidence
- User decisions load `FindPoliciesByUserUUID` only (`internal/iam/service_policy_bundle.go:172-196`; `internal/iam/repository_role_policy.go:25-28`).
- Token permissions come from role permissions for the requested API (`internal/oauth/service_token.go:740`, `:1196`).
- `docs/features/iam-authorization.md:81` documents users as principals through role policies only.

## Impact / failure scenario
Platform services that switch from token checks to the PDP silently deny users the console shows as allowed. The usual "fix" is to duplicate each role permission as a policy, and the two copies then drift.

## Root cause
IAM-008 added user principals by reusing the policy path, without bridging RBAC.

## Recommended fix
Evaluate both in one decision: treat each active role permission as an implicit allow statement `{action: <permission name>, resource: mrn:auth:<tenant>::api/<api identifier>/*}` (or a resource the caller names), merged with the role policies. Deny still wins. Document the mapping in `docs/features/iam-authorization.md` and `docs/integration/core.md` §6.

## Acceptance criteria
- [x] A user whose role holds `storage:object:read` on the storage API is allowed by `Authorize` for that action on a storage resource, with no policy attached.
- [x] An explicit deny in a role policy overrides the RBAC allow.

## Tests to add
- `internal/iam/service_policy_bundle_test.go`: RBAC-only, policy-only, both, and deny-over-RBAC.

## Related
IAM-008, ECO-008. Contract: `docs/integration/core.md` §6.

## Fix 2026-12-18

`Authorize` with `principal_type=user` now evaluates the user's role permissions (RBAC) and role policies in one decision.

- **Mapping.** Each ACTIVE permission, on an ACTIVE API, held through an ACTIVE role by an ACTIVE user of the tenant becomes an implicit allow of exactly that action on `mrn:<API's service name>:<user's tenant slug>:*:*`, sid `rbac.<permission, colons as dots>`. The ticket offered `mrn:auth:<tenant>::api/<identifier>/*`; that pattern cannot match a storage resource (acceptance criterion 1), so the grant is placed on the API's own service instead, which is the AWS shape (a service's actions on that service's resources) and keeps the token's per-API boundary. It never reaches another tenant (segment-exact, so `acme` does not cover `acmecorp`), another service, platform scope or a legacy flat resource, and a role-policy deny wins. A service name that is not an MRN segment, or an empty tenant, places the grant nowhere (deny). Token-only narrowing (`client_permissions`, `include_permissions_in_token`) is not applied: the PDP has no client and answers what the user holds.
- **Code.** `RolePolicyRepository.FindRoleGrantsByUserUUID` (`repository_role_policy.go`); `roleGrantDocument` and `userPolicies` (`service_policy_bundle.go`). The grants are cached with the user's policy set and folded into `policy_version`. A read error is a fail-closed `Unavailable` deny.
- **Invalidation.** `InvalidateRoleChange` (role, role-permission, permission and API changes all end there) now retires the PDP policy sets; API update and status change, which invalidated nothing, now do too.
- **Docs.** `docs/features/iam-authorization.md` (Role permissions in the PDP), `docs/integration/core.md` §6 (the gap note replaced by the mapping). No RPC, proto, route or migration change.
- **Tests.** `TestServiceAuthorization_UserRoleGrants` (RBAC only, policy only, both, deny over RBAC; denied: another tenant, a tenant whose slug extends it, platform scope, another service, a destructive or broader action not held, a legacy resource, a malformed MRN; unplaceable grants; read error; version; cache revoke), the repository SQL in `TestRolePolicyRepository`, invalidation in `TestDBAuthorizationTokenInvalidator_InvalidateRoleChange` and `TestAPIService_Update` / `_SetStatusByUUID`, and the real-Postgres `TestRolePolicies_RolePermissionsDecide`.
