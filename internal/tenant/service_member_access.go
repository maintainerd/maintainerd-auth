package tenant

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// authorizeMakeAdmin is who may make somebody an admin, which hands them the
// tenant's super-admin role (MTN-024): the tenant's owner, who holds it, or root
// IT acting on another tenant. Inside the root tenant every caller with
// tenant:update counts as root IT, so there only the owner may; anybody else
// could lift an accomplice above themselves.
func authorizeMakeAdmin(ctx context.Context, actorMember *TenantMember, rootIT bool) error {
	scope := tenancy.FromContext(ctx)
	fromOutside := rootIT && scope != nil && scope.CrossTenant
	if isOwner(actorMember) || fromOutside {
		return nil
	}
	return apperror.NewForbidden("only the tenant owner can make somebody an admin")
}

// holdsSuperAdmin reports whether a member role comes with the tenant's
// super-admin role.
func holdsSuperAdmin(role string) bool {
	return role == shared.TenantRoleOwner || role == shared.TenantRoleAdmin
}

// syncSuperAdmin gives or takes the super-admin role when a member's role
// changes from one side of holdsSuperAdmin to the other. It reports whether the
// user's access changed.
func (s *tenantMemberService) syncSuperAdmin(ctx context.Context, tenantID, userID int64, from, to string) (bool, error) {
	if s.ownerRoles == nil || holdsSuperAdmin(from) == holdsSuperAdmin(to) {
		return false, nil
	}
	if holdsSuperAdmin(to) {
		if err := s.ownerRoles.GrantRoleByName(ctx, userID, tenantID, shared.RoleSuperAdmin); err != nil {
			return false, apperror.NewInternal("failed to assign the super-admin role", err)
		}
		return true, nil
	}
	if err := s.ownerRoles.RevokeRoleByName(ctx, userID, tenantID, shared.RoleSuperAdmin); err != nil {
		return false, apperror.NewInternal("failed to revoke the super-admin role", err)
	}
	return true, nil
}

// authorizeManager verifies the actor is a member of the target tenant or is
// root IT acting on it (middleware.RootITOn: the cross-tenant rule granted
// this call on tenantID, or a root-tenant caller on the root tenant). It
// returns the actor's membership row in the target tenant (nil for root IT
// that is not a member) and whether the actor is root IT, which the platform-
// only member rules (adding members, assigning an owner) check.
func (s *tenantMemberService) authorizeManager(ctx context.Context, tenantID, actorUserID int64) (*TenantMember, bool, error) {
	if actorUserID <= 0 {
		return nil, false, apperror.NewForbidden("actor user is required")
	}
	targetMember, err := s.tenantMemberRepo.FindByTenantAndUser(ctx, tenantID, actorUserID)
	if err != nil {
		return nil, false, apperror.NewInternal("failed to verify tenant membership", err)
	}
	rootIT := middleware.RootITOn(ctx, tenantID)
	if targetMember == nil && !rootIT {
		return nil, false, apperror.NewForbidden("actor cannot manage this tenant")
	}
	return targetMember, rootIT, nil
}

// authorizeTenantManagement is the one tenant-management gate for REST and
// gRPC (MTN-004). A caller acting on its own tenant is judged by the
// same-tenant rules: a user must be a member of it, and a bare service only
// passes on the root tenant (the control plane managing its own tenant). Any
// other tenant goes through the cross-tenant rule, middleware.AuthorizeCrossTenant.
// The returned context carries the target's scope; pass it on to the service.
func authorizeTenantManagement(ctx context.Context, ms TenantMemberService, action string, target *TenantServiceDataResult, actorUserID int64) (context.Context, error) {
	scope := tenancy.FromContext(ctx)
	if scope == nil {
		return ctx, apperror.NewUnauthorized("authenticated actor is required")
	}
	if target.TenantID != scope.ActorTenant {
		return middleware.AuthorizeCrossTenant(ctx, action, target.TenantID)
	}
	if actorUserID <= 0 {
		if root, err := middleware.IsRootActor(ctx); err == nil && root {
			return ctx, nil
		}
		return ctx, apperror.NewForbidden("only root-tenant principals or tenant members can manage this tenant")
	}
	member, err := ms.CanManageTenant(ctx, actorUserID, target.TenantUUID)
	if err != nil {
		return ctx, err
	}
	if !member {
		return ctx, apperror.NewForbidden("you do not have access to manage this tenant")
	}
	return ctx, nil
}

// authorizeTenantDelete is the one delete rule for REST and gRPC (MTN-008):
// the owner deletes its own tenant, root IT deletes another through the
// cross-tenant rule. confirmName must repeat the tenant's name. The root
// tenant is refused by the service (refuseSystemTenantChange).
func authorizeTenantDelete(ctx context.Context, ms TenantMemberService, action string, target *TenantServiceDataResult, actorUserID int64, confirmName string) (context.Context, error) {
	scope := tenancy.FromContext(ctx)
	if scope == nil {
		return ctx, apperror.NewUnauthorized("authenticated actor is required")
	}
	if target.TenantID != scope.ActorTenant {
		granted, err := middleware.AuthorizeCrossTenant(ctx, action, target.TenantID)
		if err != nil {
			return ctx, err
		}
		ctx = granted
	} else {
		owner := false
		if actorUserID > 0 {
			var err error
			if owner, err = ms.IsTenantOwner(ctx, actorUserID, target.TenantID); err != nil {
				return ctx, err
			}
		}
		if !owner {
			return ctx, apperror.NewForbidden("only the tenant owner can delete the tenant")
		}
	}
	if confirmName != target.Name {
		return ctx, apperror.NewValidation("confirm_name must repeat the tenant's name to confirm the deletion")
	}
	return ctx, nil
}

func isOwner(m *TenantMember) bool { return m != nil && m.Role == shared.TenantRoleOwner }

// managesMembers is the admin role's part in the membership (MTN-006): the owner
// and admins add, invite and remove members. Role changes, ownership and the tenant's
// lifecycle stay the owner's.
func managesMembers(m *TenantMember) bool {
	return m != nil && (m.Role == shared.TenantRoleOwner || m.Role == shared.TenantRoleAdmin)
}

// authorizeTenantLifecycleChange enforces TEN-003 on a tenant update, shared by
// REST and gRPC. Renaming (name is the DNS slug, the tenant's identity) and
// changing status (deactivate/reactivate) are owner actions: a plain member
// holding tenant:update may still edit display name and description. Suspension
// and pending are platform lifecycle states that only a system-tenant actor sets
// or lifts, so a suspended tenant cannot reactivate itself. name "" means the
// caller is not changing the name.
func authorizeTenantLifecycleChange(ctx context.Context, ms TenantMemberService, actorIsSystem bool, actorUserID int64, current *TenantServiceDataResult, name, status string) error {
	if current == nil {
		return apperror.NewNotFound("tenant")
	}
	nameChanged := name != "" && name != current.Name
	statusChanged := status != current.Status
	if actorIsSystem || (!nameChanged && !statusChanged) {
		return nil
	}
	if statusChanged && (current.Status == shared.StatusSuspended || status == shared.StatusSuspended || status == shared.StatusPending) {
		return apperror.NewForbidden("only the platform operator can suspend a tenant or lift a suspension")
	}
	owner, err := ms.IsTenantOwner(ctx, actorUserID, current.TenantID)
	if err != nil {
		return err
	}
	if !owner {
		return apperror.NewForbidden("only the tenant owner can rename the tenant or change its status")
	}
	return nil
}

// authorizeAddMember is who may add a member (MTN-006): the tenant's owner or
// an admin, or root IT granted the tenant. Assigning the owner role is root
// IT's alone, and only to an ownerless tenant (addMember checks that). Making an
// admin is the owner's or root IT's (authorizeMakeAdmin).
func (s *tenantMemberService) authorizeAddMember(ctx context.Context, tenantID, actorUserID int64, role string) error {
	actorMember, rootIT, err := s.authorizeManager(ctx, tenantID, actorUserID)
	if err != nil {
		return err
	}
	if role == shared.TenantRoleOwner && !rootIT {
		return apperror.NewForbidden("only root IT can assign a tenant owner")
	}
	if !rootIT && !managesMembers(actorMember) {
		return apperror.NewForbidden("only the tenant owner or an admin can manage members")
	}
	if role == shared.TenantRoleAdmin {
		return authorizeMakeAdmin(ctx, actorMember, rootIT)
	}
	return nil
}
