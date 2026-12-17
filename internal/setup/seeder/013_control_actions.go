package seeder

import model "github.com/maintainerd/maintainerd-auth/internal/iam"

// The default control policy is what an orchestrator gets when it asks for
// nothing narrower (IAM-028, ADR-0006 §2). It grants the creation and read
// actions core's use cases need, each on the narrowest MRN that use case
// names, and denies destruction and secret access outright.
//
// Every action in it guards a core-provisioning gRPC method.
// TestDefaultControlPolicyMatchesTheCoreSurface derives that surface from the
// interceptor's own maps, so an RPC whose permission is neither granted nor
// deliberately withheld fails the build instead of silently drifting.
//
// Deliberately absent, and why:
//
//   - user:* and account:*:self — between them these read and mutate every end
//     user on the instance. An orchestrator provisions tenants and their
//     configuration and never needs them.
//
//   - security-setting:*, ip-restriction-rule:* — the defences themselves.
//
//   - audit:read, auth_event:* — the evidence trail, withheld with the defences
//     so a compromised orchestrator cannot lower the controls and then erase
//     the record of having done so.
//
//   - tenant:update — suspension, membership and renames stay with a delegated
//     human (ADR-0006 §2); billing suspension is its own narrow action (IAM-033).
//
//   - service:policy:remove — the machine path may detach a policy from a
//     system service (IAM-002), so it is not a default. Core rotates a policy
//     by editing it (policy:update) or disabling it instead.
//
//   - every :delete and client:secret:* — denied by an explicit statement, so a
//     second policy attached to the same principal cannot add them back.

// ControlRPCSurface is the resource the interceptor's first PDP check names:
// the gRPC method being called (grpc_interceptors.go). MRN patterns never match
// it, so each allow statement also names it; the MRN entries scope the target,
// which the handler asks about separately (IAM-013).
const ControlRPCSurface = "/maintainerd.auth.v1.*"

// DefaultControlTenantActions act on customer tenants, so their resource is
// every tenant record (mrn:auth:*::tenant/*).
var DefaultControlTenantActions = []string{
	"tenant:create",
	"tenant:read",
	// Billing suspend and reactivate only (IAM-033); tenant:update stays out.
	"tenant:status:billing",
	// Hand a new customer tenant to its owner (ECO-038): an emailed invite,
	// refused once the tenant has an owner.
	"tenant:owner:invite",
	"tenant-setting:read",
	"tenant-setting:update",
}

// DefaultControlAppActions register first-party apps, which live in the root
// tenant (ADR-0006 §4), so their resource is that tenant only. The :update
// actions let core fix and disable what it provisioned (ECO-036); the services
// refuse edits of is_system records, so the instance's own objects and core's
// control policy stay out of reach.
var DefaultControlAppActions = []string{
	"service:create",
	"service:read",
	"service:update",
	"service:policy:assign",
	"api:create",
	"api:read",
	"api:update",
	"permission:create",
	"permission:read",
	"permission:update",
	"policy:create",
	"policy:read",
	"policy:update",
	"client:create",
	"client:read",
	"client:update",
	"client:api:create",
	"client:api:read",
	"client:api:permission:create",
	"client:api:permission:read",
	"role:create",
	"role:read",
	"role:update",
	"role:permission:create",
	// Registering a federation gives a provisioned workload a platform-attested
	// identity instead of an injected secret.
	"workload-identity-federation:create",
	"workload-identity-federation:read",
	"workload-identity-federation:update",
}

// DefaultControlDeniedActions are refused on every resource, whatever else the
// principal holds.
var DefaultControlDeniedActions = []string{"*:delete", "client:secret:*"}

// DefaultControlPolicy is the default control policy for an instance whose
// root tenant is rootTenant (its slug, a valid MRN segment).
func DefaultControlPolicy(rootTenant string) model.PolicyDocument {
	return model.PolicyDocument{
		Version: "v1",
		Statement: []model.PolicyStatement{
			{
				Sid: "tenants", Effect: "allow",
				Action:   append([]string(nil), DefaultControlTenantActions...),
				Resource: []string{"mrn:auth:*::tenant/*", ControlRPCSurface},
			},
			{
				Sid: "first-party-apps", Effect: "allow",
				Action:   append([]string(nil), DefaultControlAppActions...),
				Resource: []string{"mrn:auth:" + rootTenant + "::*", ControlRPCSurface},
			},
			{
				Sid: "no-destruction", Effect: "deny",
				Action:   append([]string(nil), DefaultControlDeniedActions...),
				Resource: []string{"*"},
			},
		},
	}
}
