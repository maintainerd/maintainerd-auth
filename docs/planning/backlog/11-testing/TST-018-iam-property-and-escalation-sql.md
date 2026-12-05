# TST-018: IAM evaluator lacks property tests; the privilege-escalation guard's SQL and the client-role handler are at 0 %

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Test gap |
| Severity | Medium |
| Tier | Property · Integration · Unit |
| Component | `internal/iam/policy_evaluator.go`, `internal/client/repository_grant_authority.go`, `internal/client/handler_client_role.go`, `internal/client/service_client.go:2701-2760`, `internal/iam` role/permission assignment |

## Summary
The evaluator's tables are good: deny wins, fail-closed on unknown version or effect, the MRN type wall. But `wildcardMatch` is a hand-rolled glob, and the evaluator's guarantees are algebraic (order independence, deny dominance, allow monotonicity). Property tests prove those far better than 30 table rows.

The escalation guard `assertClientGrantWithinActorAuthority` is tested at service level with mocked permission sets. The **SQL** that computes "what the actor holds" (`ActorPermissionNames`, `RolePermissionNames`) is 0 %, and the doc comment says it "filters every hop exactly the way the request auth does". If that SQL over-reports (inactive roles, other tenants, soft-deleted permissions), the guard approves escalations. The REST handler for client role assignment is also 0 %.

## Current state
- `iam/policy_evaluator_test.go:5-50,52-125,126-145,161-194,194-225`: table-driven and deep.
- No `rapid`, `gopter` or `testing/quick` anywhere (grep of `go.mod` and tests).
- `client/service_client_test.go` has "an actor cannot grant a role carrying a permission they do not hold" (service level, mocks).
- `go tool cover -func`: `repository_grant_authority.go:44 ActorPermissionNames 0.0%`, `:69 RolePermissionNames 0.0%`, `handler_client_role.go:45 AssignRole`, `:102 RemoveRole`, `:146 ListRoles` 0.0%; `repository_client_role.go` `AssignRole`/`RemoveRole`/`ResolvePermissions` 0.0%.
- `tenant` has "regular tenant member cannot assign owner"; `iam/role_service_actor_test.go` exists.

## Test cases
| # | Case (given / when / then) | Asserts | Status |
|---|---|---|---|
| 1 | Property, deny dominance: ∀ docs D, ∀ request q, ∀ deny statement S matching q → `Evaluate(D ∪ {S}, q).Allowed == false` | rapid, 10k cases | ⬜ Todo |
| 2 | Property, order independence: ∀ permutation π of docs and statements → same decision | — | ⬜ Todo |
| 3 | Property, allow monotonicity: removing any allow never flips deny → allow; adding a non-matching statement never changes the decision | — | ⬜ Todo |
| 4 | Property, wildcard soundness: `wildcardMatch(p, v)` ⇔ `regexp.MatchString(globToRegex(p), v)` for random p and v over `[a-z:*]` | reference oracle | ⬜ Todo |
| 5 | Property, case: `Effect` is case-insensitive (`DENY`, `Deny`), and action matching is case-**sensitive** by design (pin it) | — | ⬜ Todo |
| 6 | Fuzz `FuzzWildcardMatch` (no panic; agrees with the oracle) | — | ⬜ Todo |
| 7 | Integration: actor with role R1 (active) and R2 (**inactive**); `ActorPermissionNames` | excludes R2's permissions | ⬜ Todo |
| 8 | Integration: actor holds permission P in tenant B only; grants in tenant A | P is not counted, so escalation is refused | ⬜ Todo |
| 9 | Integration: soft-deleted permission or role; disabled permission (`status`) | excluded | ⬜ Todo |
| 10 | Integration: `RolePermissionNames` for a role whose permissions span services or APIs | complete set, nothing dropped (under-reporting would also be an escalation) | ⬜ Todo |
| 11 | Handler: `POST /clients/{id}/roles` by an actor lacking an elevated permission in the role | 403; no `client_roles` row; audit "denied" | ⬜ Todo |
| 12 | Handler: assigning a role from another tenant to a client | 404 | ⬜ Todo |
| 13 | User role assignment: an actor cannot assign a role containing permissions they lack; an actor cannot remove the last tenant owner; self-assignment of admin is refused | — | 🟨 Partial |
| 14 | Policy attach to a service via REST and gRPC: same escalation rule | — | ⬜ Todo |

## Harness / tooling needed
- `pgregory.net/rapid` (add to `go.mod`); generators for `PolicyDocument`/`AuthzRequest` over a small alphabet so collisions are frequent.
- TST-011 harness for cases 7–10.

## Done when
- [ ] Properties 1–4 run in CI
- [ ] `repository_grant_authority.go` and `handler_client_role.go` are ≥ 95 % covered
- [ ] A seeded escalation attempt via every assignment surface (user role, client role, service policy) is refused in integration

## Related
SECURITY-TEST-MATRIX rows 27–28; TST-011, TST-019, TST-020.

## Fix 2026-11-28 (sweep 3)
Tests only.
- Cases 1–5 (`internal/iam/policy_evaluator_property_test.go`): 10,000 random documents each over a small colliding alphabet (fixed seeds, no new dependency): deny dominance, order independence of the decision, allow monotonicity (removing allows never grants; a non-matching well-formed statement never changes the decision), `wildcardMatch` ⇔ regexp oracle, effect case-insensitive / action case-sensitive (pinned).
- Case 6: `FuzzWildcardMatch` against the same oracle.
- Cases 7–10 (`tests/integration/repository/grant_authority_test.go`, real Postgres): `ActorPermissions` excludes inactive roles, deleted roles, inactive and deleted permissions, and another tenant's grants; `RolePermissions` returns every live permission across APIs, parked (inactive) ones included, deleted ones not. Mutation-checked: dropping the role status/deleted filter fails it.

Left open: cases 11–14 (client-role REST handler escalation and cross-tenant role, user-role and service-policy surfaces at integration level).

## Fix 2026-12-03
Not advanced. Plan, on the integration harness with `regularTenant`: case 11 `POST /clients/{uuid}/roles` by an actor lacking an elevated permission of the role → 403 and no `client_roles` row; case 12 a role of another tenant → 404 (the TST-013 matrix already shows no foreign role is reachable by id); case 13 user-role assignment escalation and last-owner removal; case 14 the same rule for service policies over REST and gRPC.

## Fix 2026-12-04
Cases added (real stack, `tests/integration/escalation_test.go` `TestEscalation_AssignmentSurfaces`): a tenant admin holding `client:role:create`, `user:update`, `service:policy:assign` but not `user:delete`, signed in to the tenant console and stepped up:
- Case 11: `POST /clients/{id}/roles` with a role carrying `user:delete` → 403, no `client_roles` row, a non-success `management_audit_log` row for the actor; a role inside the actor's authority → 2xx and one row.
- Case 12: covered by TST-013 `TestTenantIsolation_ForeignReferencesOnCreate/client_gets_B's_role` (another tenant's role → same 404 as a missing one, no row).
- Case 13: `POST /users/{id}/roles` with that role to another user and to themself → 403, no row; self-assignment of `super-admin` → 403; a subset role → 2xx. Last-owner removal is pinned at unit level (`service_member_test.go` "owner cannot be removed directly", "owner cannot be directly demoted").
- Case 14 (REST): `POST /services/{id}/policies/{id}` for a policy allowing `user:delete` → 403, no `service_policies` row; a policy within authority → 2xx.

No bugs found.

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run TestEscalation_AssignmentSurfaces ./tests/integration/`.

**DB:** none

## Fix 2026-12-05
Case 14, gRPC half: `tests/integration/escalation_grpc_test.go` `TestEscalation_GRPCServicePolicy`, on the real gRPC surface and interceptor chain (the bufconn seam added for TST-013) against real Postgres, so no mock is involved and the iam gRPC mock's dropped `actorUserID` no longer matters. A tenant user holding `service:policy:assign` and `client:role:create` but not `user:delete` delegates to the tenant's service principal (RFC 8693 `act` token): `AssignServicePolicy` with a policy allowing `user:delete` → PermissionDenied and no `service_policies` row; with a policy allowing `client:role:create` → OK and one row. A bare service principal (no human) attaching the `user:delete` policy succeeds: pinned as the documented design (a service principal's grant is the PDP decision on the RPC). Dropping the `actorUserID` hand-off in `internal/iam/handler_service_grpc.go` would make the first subtest fail.

No bugs found.

**Tests:** `GOMAXPROCS=2 go test -p 1 -count=1 -tags integration -run 'TestEscalation_GRPCServicePolicy' ./tests/integration/`

**DB:** none
