# IAM-020: Creating, editing or deleting a workload-identity federation needs no step-up, though it issues a standing keyless credential for a client

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Best practice |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/federation/routes.go`, `internal/iam/routes.go`, `internal/client/routes.go` |
| Standard | NIST SP 800-63B §4.3 / plan/auth README "step-up-gated secret rotation"; OWASP ASVS 4.0.3 V4.3.1 |

## Summary
Within the package, every edge that "re-points authorization already in force" requires `RequireStepUp` (acr=2): role permissions, policy update and attach, and API and service edits. Client secret rotation and client URI changes are also gated. A federation is functionally a client credential that never expires: "tokens from issuer X with subject pattern Y may act as client C". Yet create, update (including changing `issuer_url` or `subject_pattern`) and delete are guarded by permission only. A stolen acr=1 console session can plant a backdoor federation that survives password resets and secret rotation.

## Evidence
`internal/federation/routes.go:30-37`
```go
r.With(middleware.PermissionMiddleware([]string{"workload-identity-federation:create"})).
    Post("/", handler.Create)
r.With(middleware.PermissionMiddleware([]string{"workload-identity-federation:update"})).
    Put("/{workload_identity_federation_uuid}", handler.Update)
```
Compare `internal/client/routes.go:37` (`client:secret:rotate` + `RequireStepUp`) and `internal/iam/routes.go:225-229` (service-policy assign/remove + `RequireStepUp`, with the rationale "This edge is where an inert policy document starts deciding real requests").

## Impact / failure scenario
An attacker with a hijacked acr=1 admin session (XSS, token theft) creates a federation trusting an issuer they control, mapped to a privileged m2m client. Persistent machine access follows, with no MFA ever required.

## Root cause
The step-up audit of IAM routes did not include the federation package.

## Recommended fix
Add `middleware.RequireStepUp` to POST, PUT and DELETE in `WorkloadIdentityFederationRoute`. Add the WIF routes to the step-up route test (`internal/iam/routes_stepup_test.go` pattern).

## Acceptance criteria
- [ ] An acr=1 token receives 403 `step_up_required` on federation create, update and delete.
- [ ] Reads stay at acr=1.

## Tests to add
- `federation` routes test mirroring `routes_stepup_test.go`.

## Related
IAM-004, IAM-017, IAM-018. Area 03 (step-up semantics).

## Re-audit 2026-11-28 (area 05)
Re-confirmed (`internal/federation/routes.go`, no `RequireStepUp`). One more gap on the same edge: neither `Create` (`internal/federation/service_workload_identity_federation.go:297-310`) nor the exchange checks the mapped client's type or grants — only active + same tenant. A federation can therefore be mapped to a public or traditional client. `resolveServiceBinding` (`internal/client/service_binding.go:40-46`) already enforces "m2m only" for the comparable service binding; the same rule should apply here.

## Fix 2026-11-28
- `internal/federation/routes.go`: `middleware.RequireStepUp` on POST, PUT and DELETE `/workload-identity-federations`. Reads unchanged. The gRPC WIF methods are PDP-gated service calls and were left alone (see IAM-019 on aligning the gRPC step-up list).
- Tests: `TestWIFMutationRoutesRequireStepUp` (acr=1 → 403 `step_up_required` on all three; failed before the fix by reaching the handler).

---
