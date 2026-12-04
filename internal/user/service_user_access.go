package user

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// assertCanManageUser refuses an administrative change to an account more
// privileged than the actor's (IDP-005).
//
// assertCanGrantRoles stops "may I edit users?" from meaning "may I make anyone
// a super-admin?", but taking over an EXISTING privileged account (set its
// password, repoint and re-verify its email, suspend it, link an identity to it)
// reached the same place. So: the tenant owner can be managed only by the owner,
// and any other target holding an elevated permission the actor does not hold
// is refused. Acting on yourself is not an escalation.
// AssertCanManage implements UserService.
func (s *userService) AssertCanManage(ctx context.Context, userUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) error {
	target, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities.Tenant")
	if err != nil || target == nil || !userHasTenantAccess(target, tenantID) {
		return apperror.NewNotFoundWithReason("user not found or access denied")
	}
	return s.assertActorCanManageUser(ctx, actorUserUUID, target, tenantID)
}

// assertActorCanManageUser resolves the actor, checks it shares the target's
// tenant, then applies assertCanManageUser.
func (s *userService) assertActorCanManageUser(ctx context.Context, actorUserUUID uuid.UUID, target *User, tenantID int64) error {
	actor, err := s.userRepo.FindByUUID(ctx, actorUserUUID, "UserIdentities.Tenant")
	if err != nil || actor == nil {
		return apperror.NewNotFoundWithReason("actor user not found")
	}
	if err := validateActorTenant(ctx, actor, target.UserIdentities[0].Tenant); err != nil {
		return err
	}
	return assertCanManageUser(ctx, s.userRepo, actor, target, tenantID)
}

func assertCanManageUser(ctx context.Context, repo UserRepository, actor *User, target *User, tenantID int64) error {
	if actor.UserID == target.UserID {
		return nil
	}
	isOwner, err := repo.IsTenantOwner(ctx, target.UserID, tenantID)
	if err != nil {
		return apperror.NewInternal("could not resolve tenant ownership", err)
	}
	if isOwner {
		return apperror.NewForbidden("only the tenant owner can manage the tenant owner's account")
	}
	targetHeld, err := repo.EffectivePermissions(ctx, target.UserID, tenantID)
	if err != nil {
		return apperror.NewInternal("could not resolve the target user's permissions", err)
	}
	if shared.FirstElevatedPermission(shared.PermissionNames(targetHeld)) == "" {
		return nil
	}
	actorHeld, err := repo.EffectivePermissions(ctx, actor.UserID, tenantID)
	if err != nil {
		// Fail CLOSED, as assertCanGrantRoles does.
		return apperror.NewInternal("could not resolve the acting user's permissions", err)
	}
	if unheld := shared.FirstUnheldElevatedPermissionRef(targetHeld, actorHeld); unheld != "" {
		return apperror.NewForbidden(fmt.Sprintf(
			"you cannot manage a user holding %q because you do not hold it", unheld))
	}
	return nil
}

// findTenantUser is the one admin-route tenant-isolation lookup (ARC-001): it
// returns the user only when it has an identity in tenantID, so a guessed UUID
// from another tenant reads as "not found".
func findTenantUser(ctx context.Context, repo UserRepository, userUUID string, tenantID int64) (*User, bool) {
	u, err := repo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || u == nil || !userHasTenantAccess(u, tenantID) {
		return nil, false
	}
	return u, true
}

func userHasTenantAccess(user *User, tenantID int64) bool {
	for _, identity := range user.UserIdentities {
		if identity.TenantID == tenantID {
			return true
		}
	}
	return false
}

func ValidateTenantAccess(actor *User, target *Tenant) error {
	var ids []int64
	if actor != nil {
		for _, identity := range actor.UserIdentities {
			ids = append(ids, identity.TenantID)
		}
	}
	var targetID int64
	if target != nil {
		targetID = target.TenantID
	}
	return tenancy.ActorAccess(actor != nil, ids, target != nil, targetID)
}

// validateActorTenant is ValidateTenantAccess, except that root IT granted
// the target tenant by the cross-tenant rule passes (MTN-004). Only
// middleware.AuthorizeCrossTenant grants that; a same-tenant call stays strict.
func validateActorTenant(ctx context.Context, actor *User, target *Tenant) error {
	if target != nil && middleware.RootITOn(ctx, target.TenantID) {
		return nil
	}
	return ValidateTenantAccess(actor, target)
}
