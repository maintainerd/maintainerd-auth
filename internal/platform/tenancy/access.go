package tenancy

import "github.com/maintainerd/maintainerd-auth/internal/platform/apperror"

// ActorAccess is the one strict tenant-isolation rule for a user acting on a
// tenant (ARC-005): access only to a tenant the actor holds an identity in.
// A system-tenant identity is deliberately no cross-tenant override here; that
// grant is middleware.AuthorizeCrossTenant's alone. Each domain's
// ValidateTenantAccess adapts its own User/Tenant types to these arguments.
func ActorAccess(actorFound bool, actorTenantIDs []int64, targetFound bool, targetTenantID int64) error {
	if !actorFound {
		return apperror.NewUnauthorized("actor user not found")
	}
	if !targetFound {
		return apperror.NewNotFoundWithReason("tenant not found")
	}
	if len(actorTenantIDs) == 0 {
		return apperror.NewForbidden("actor user has no identities")
	}
	for _, id := range actorTenantIDs {
		if id == targetTenantID {
			return nil
		}
	}
	return apperror.NewForbidden("tenant access denied")
}
