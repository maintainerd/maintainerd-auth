package client

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/mrn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

func (s *clientService) requireActorTenantAccess(ctx context.Context, actorUserUUID uuid.UUID, tenantID int64) (int64, error) {
	actorUser, err := s.actors.FindActor(ctx, actorUserUUID)
	if err != nil || actorUser == nil {
		return 0, apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
	}
	if err := validateActorTenant(ctx, actorUser, &Tenant{TenantID: tenantID}); err != nil {
		return 0, err
	}
	return actorUser.UserID, nil
}

// clientForGrant resolves who links APIs and permissions to a client, and the
// client. The returned actor id is nil for a service principal, which may only
// wire the m2m client of a service, the credential Create lets it mint
// (ECO-043); the gRPC handler has pinned its token to tenantID.
func (s *clientService) clientForGrant(ctx context.Context, tenantID int64, clientUUID uuid.UUID, actor ClientActor) (*Client, *int64, error) {
	var actorID *int64
	switch {
	case actor.UserUUID != nil:
		id, err := s.requireActorTenantAccess(ctx, *actor.UserUUID, tenantID)
		if err != nil {
			return nil, nil, err
		}
		actorID = &id
	case actor.ServiceName == "":
		return nil, nil, apperror.NewForbidden("granting a client an API requires an acting principal")
	}

	target, err := s.clientRepo.FindByUUIDAndTenantID(ctx, clientUUID, tenantID)
	if err != nil {
		return nil, nil, err
	}
	if target == nil {
		return nil, nil, apperror.NewNotFoundWithReason("auth client not found")
	}
	if actorID == nil {
		if target.ClientType != shared.ClientTypeM2M || target.ServiceID == nil {
			return nil, nil, apperror.NewForbidden(
				"a service principal may only grant APIs to an m2m client bound to a service")
		}
		if target.IsSystem {
			return nil, nil, apperror.NewValidation("system auth client cannot be updated")
		}
	}
	return target, actorID, nil
}

func ValidateTenantAccess(actor *shared.ActorRef, target *Tenant) error {
	var ids []int64
	if actor != nil {
		ids = actor.TenantIDs
	}
	var targetID int64
	if target != nil {
		targetID = target.TenantID
	}
	return tenancy.ActorAccess(actor != nil, ids, target != nil, targetID)
}

// assertClientGrantWithinActorAuthority refuses to grant a client a permission
// the acting user does not already hold themselves.
//
// A client's permissions ARE an access token's permissions: the token service
// resolves client_roles → role_permissions plus the direct client_permissions
// rows into the `permissions` claim of every client_credentials token
// (oauth.service_token clientCredentials path). Without this guard "may I
// configure a client?" silently meant "may I mint a token holding anything?" —
// an admin with only client:role:create or client:api:permission:create could
// attach tenant:delete to a client they control, run one client_credentials
// exchange, and call the management API with a permission they were never
// granted. Route guards match on the permission NAME and never ask who attached
// it.
//
// This is the same containment rule iam.assertNoPrivilegeEscalation applies to
// role→permission grants and the user domain applies to user→role grants: a
// super-admin is seeded with every administrative permission, so it does not
// restrict them and needs no special case.
//
// Only elevated (management-plane) permissions are gated: account:…:self and
// public:… confer nothing beyond the holder's own account.
func (s *clientService) assertClientGrantWithinActorAuthority(ctx context.Context, actorUserID, tenantID int64, granting []shared.PermissionRef) error {
	if shared.FirstElevatedPermission(shared.PermissionNames(granting)) == "" {
		return nil
	}
	held, err := s.actorPermissions(ctx, actorUserID, tenantID)
	if err != nil {
		return err
	}
	if unheld := shared.FirstUnheldElevatedPermissionRef(granting, held); unheld != "" {
		return clientGrantForbidden(unheld)
	}
	return nil
}

// assertServiceMayGrantPermissions is the same boundary for a service actor,
// which holds no permissions of its own: its policy must allow this call's
// action on each permission's MRN, as for role wiring (IAM-013).
func assertServiceMayGrantPermissions(ctx context.Context, target *Client, granting []shared.PermissionRef) error {
	tenantName := ""
	if target.Tenant != nil {
		tenantName = target.Tenant.Name
	}
	for _, p := range granting {
		res := mrn.MRN{Service: "auth", Tenant: tenantName, ResourcePath: "permission/" + p.Name}.String()
		if err := middleware.GRPCAuthorizeResource(ctx, res); err != nil {
			return apperror.NewForbidden(fmt.Sprintf("this service may not grant %q: its policy does not allow it on %s", p.Name, res))
		}
	}
	return nil
}

// actorPermissions reads what the actor holds, failing CLOSED: with no way to
// read it, or an unreadable set, there is no telling an escalation from a
// legitimate grant.
func (s *clientService) actorPermissions(ctx context.Context, actorUserID, tenantID int64) ([]shared.PermissionRef, error) {
	if s.actors == nil {
		return nil, apperror.NewInternal("could not resolve the acting user's permissions", nil)
	}
	held, err := s.actors.EffectivePermissions(ctx, actorUserID, tenantID)
	if err != nil {
		return nil, apperror.NewInternal("could not resolve the acting user's permissions", err)
	}
	return held, nil
}

func clientGrantForbidden(unheld string) error {
	return apperror.NewForbidden(fmt.Sprintf(
		"you cannot grant %q to a client because you do not hold it", unheld))
}

// assertServiceBindingWithinActorAuthority applies the containment rule to the
// client→service edge (IAM-025). Binding hands the client the service's whole
// policy bundle, so a human may bind only to a service whose allow actions they
// already hold, and never to a system service (the orchestrator's control
// principal and the setup-provisioned catalog services), which setup wires.
//
// A service principal (nil actorUserID) is not contained here: its grant is the
// PDP decision on the RPC, and core's steward binds its catalog clients this way.
func (s *clientService) assertServiceBindingWithinActorAuthority(ctx context.Context, actorUserID *int64, tenantID int64, bound *shared.ServiceRef) error {
	if bound == nil || actorUserID == nil {
		return nil
	}
	if bound.IsSystem {
		return apperror.NewValidation("a client cannot be bound to a system service outside setup")
	}
	if s.services == nil {
		return apperror.NewInternal("could not resolve the permissions this service grants", nil)
	}
	docs, err := s.services.ServicePolicyDocuments(ctx, bound.ServiceID)
	if err != nil {
		// Fail CLOSED: an unreadable bundle must not be treated as an empty one.
		return apperror.NewInternal("could not resolve the permissions this service grants", err)
	}
	actions, err := shared.PolicyAllowActions(docs...)
	if err != nil {
		return apperror.NewInternal("could not read a policy attached to this service", err)
	}
	if shared.FirstElevatedPermission(actions) == "" {
		return nil
	}
	held, err := s.actorPermissions(ctx, *actorUserID, tenantID)
	if err != nil {
		return err
	}
	// Policy actions are names, so this edge compares names.
	if unheld := shared.FirstUnheldElevatedPermission(actions, shared.PermissionNames(held)); unheld != "" {
		return clientGrantForbidden(unheld)
	}
	return nil
}

func boundServiceIDOf(bound *shared.ServiceRef) *int64 {
	if bound == nil {
		return nil
	}
	return &bound.ServiceID
}

// validateActorTenant is ValidateTenantAccess, except that root IT granted
// the target tenant by the cross-tenant rule passes (MTN-004). Only
// middleware.AuthorizeCrossTenant grants that; a same-tenant call stays strict.
func validateActorTenant(ctx context.Context, actor *shared.ActorRef, target *Tenant) error {
	if target != nil && middleware.RootITOn(ctx, target.TenantID) {
		return nil
	}
	return ValidateTenantAccess(actor, target)
}
