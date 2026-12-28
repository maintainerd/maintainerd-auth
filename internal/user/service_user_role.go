package user

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// assertCanGrantRoles refuses to hand out a role carrying a permission the actor
// does not already hold.
//
// Assigning a role IS granting its permissions, so "may I edit users?" must not
// mean "may I make anyone a super-admin?". Holding user:update alone was enough
// to assign the tenant's super-admin role to yourself. A super-admin is seeded
// with every administrative permission, so the rule does not restrict them and
// needs no special case. Only elevated permissions are gated — account:…:self
// and public:… confer nothing beyond the holder's own account.
func (s *userService) assertCanGrantRoles(ctx context.Context, repo UserRepository, actorUserUUID uuid.UUID, tenantID int64, roles []Role) error {
	var granting []shared.PermissionRef
	for _, role := range roles {
		for _, rp := range role.RolePermissions {
			granting = append(granting, shared.PermissionRef{ID: rp.Permission.PermissionID, Name: rp.Permission.Name})
		}
	}
	if shared.FirstElevatedPermission(shared.PermissionNames(granting)) == "" {
		return nil
	}

	actor, err := repo.FindByUUID(ctx, actorUserUUID)
	if err != nil || actor == nil {
		return apperror.OnMiss(err, apperror.NewForbidden("the acting user could not be resolved"))
	}
	held, err := repo.EffectivePermissions(ctx, actor.UserID, tenantID)
	if err != nil {
		// Fail CLOSED: an unreadable actor permission set is not "holds everything".
		return apperror.NewInternal("could not resolve the acting user's permissions", err)
	}
	if unheld := shared.FirstUnheldElevatedPermissionRef(granting, held); unheld != "" {
		return apperror.NewForbidden(fmt.Sprintf(
			"you cannot assign a role granting %q because you do not hold it", unheld))
	}
	return nil
}

func (s *userService) AssignUserRoles(ctx context.Context, userUUID uuid.UUID, roleUUIDs []uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.assignRoles")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	var userWithRoles *User

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		// Check if user exists and preload identities for tenant validation
		user, err := s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities")
		if err != nil || user == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("user"))
		}

		// Validate tenant ownership.
		if !userHasTenantAccess(user, tenantID) {
			return apperror.NewNotFound("user")
		}

		// Validate and assign roles
		roleUUIDStrs := make([]string, len(roleUUIDs))
		for i, id := range roleUUIDs {
			roleUUIDStrs[i] = id.String()
		}
		roles, err := s.roleRepo.FindByUUIDs(txCtx, roleUUIDStrs, "RolePermissions.Permission")
		if err != nil {
			return err
		}
		if len(roles) != len(roleUUIDs) {
			return apperror.NewNotFound("role")
		}
		for _, role := range roles {
			if role.TenantID != tenantID {
				return apperror.NewNotFound("role")
			}
		}
		// A deactivated role can no longer be assigned (IAM-035). Checked for the
		// whole batch before anything is written.
		for _, role := range roles {
			if role.Status != shared.StatusActive {
				return apperror.NewValidation("role \"" + role.Name + "\" is inactive and cannot be assigned")
			}
		}

		if err := s.assertCanGrantRoles(txCtx, s.userRepo, actorUserUUID, tenantID, roles); err != nil {
			return err
		}

		for _, role := range roles {

			// Check if user already has this role
			existingUserRole, err := s.userRoleRepo.FindByUserIDAndRoleID(txCtx, user.UserID, role.RoleID)
			if err != nil {
				return err
			}
			if existingUserRole != nil {
				continue // Skip if already assigned
			}

			// Create user-role association
			userRole := &UserRole{
				UserID: user.UserID,
				RoleID: role.RoleID,
			}

			_, err = s.userRoleRepo.Create(txCtx, userRole)
			if err != nil {
				return err
			}
		}

		// Fetch user with roles for response
		userWithRoles, err = s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
		if err != nil {
			return err
		}

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeUserRoleAssigned, 1, tenantID,
			).SetSubject(&userWithRoles.UserUUID, "user")); emitErr != nil {
				return emitErr
			}
		}
		s.recordUser(txCtx, tenantID, "user.assign_roles", userUUID, auditlog.Change{After: map[string]any{"role_ids": roleUUIDs}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "assign user roles failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, userWithRoles.UserIdentities)
	// Revoke all active sessions so the permission change takes effect immediately.
	s.endSessionsAfterRoleChange(ctx, userWithRoles.UserID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		TargetUserID: &userWithRoles.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryAuthz,
		EventType:    authevent.AuthEventTypePrivilegePermissionsChanged,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("Roles assigned to user: %s", userWithRoles.Username)),
	})

	return toUserServiceDataResult(userWithRoles), nil
}

func (s *userService) RemoveUserRole(ctx context.Context, userUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUUID uuid.UUID) (*UserServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "user.removeRole")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID))

	var userWithRoles *User

	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		tx := database.Conn(txCtx, s.db)

		// Check if user exists and preload identities for tenant validation
		user, err := s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities")
		if err != nil || user == nil {
			return apperror.OnMiss(err, apperror.NewNotFound("user"))
		}

		// Validate tenant ownership.
		if !userHasTenantAccess(user, tenantID) {
			return apperror.NewNotFound("user")
		}
		// Stripping a role from a more privileged user is a takeover step too
		// (IDP-005): same actor rule as Update/SetStatus.
		actor, err := s.userRepo.FindByUUID(txCtx, actorUUID, "UserIdentities.Tenant")
		if err != nil || actor == nil {
			return apperror.OnMiss(err, apperror.NewNotFoundWithReason("actor user not found"))
		}
		if err := assertCanManageUser(txCtx, s.userRepo, actor, user, tenantID); err != nil {
			return err
		}

		// Find role by UUID
		role, err := s.roleRepo.FindByUUID(txCtx, roleUUID)
		if err != nil {
			return err
		}
		if role == nil {
			return apperror.NewNotFound("role")
		}
		if role.TenantID != tenantID {
			return apperror.NewNotFound("role")
		}

		// The tenant owner's super-admin role is inseparable from ownership: it must
		// not be revocable while they remain owner. Ownership must be transferred
		// first (which reassigns super-admin atomically in the tenant member
		// service). Without this guard, anyone holding user:role:assign could strip
		// super-admin from the owner via the parallel user_roles table, bypassing
		// the tenant_members owner protections and locking the owner out.
		if role.Name == shared.RoleSuperAdmin {
			var ownerCount int64
			if cErr := tx.Table("tenant_members").
				Where("tenant_id = ? AND user_id = ? AND role = ? AND deleted_at IS NULL", tenantID, user.UserID, shared.TenantRoleOwner).
				Count(&ownerCount).Error; cErr != nil {
				return apperror.NewInternal("failed to verify tenant ownership", cErr)
			}
			if ownerCount > 0 {
				return apperror.NewValidation("cannot revoke the super-admin role from the tenant owner — transfer ownership first")
			}
		}

		// Remove user-role association
		err = s.userRoleRepo.DeleteByUserIDAndRoleID(txCtx, user.UserID, role.RoleID)
		if err != nil {
			return err
		}

		// Fetch user with roles for response
		userWithRoles, err = s.userRepo.FindByUUID(txCtx, userUUID, "UserIdentities.IdentityProvider", "UserIdentities.Tenant", "Roles")
		if err != nil {
			return err
		}

		if s.eventService != nil {
			if _, emitErr := s.eventService.Emit(txCtx, event.NewIntegrationEvent(
				event.EventTypeUserRoleRemoved, 1, tenantID,
			).SetSubject(&userWithRoles.UserUUID, "user")); emitErr != nil {
				return emitErr
			}
		}
		s.recordUser(txCtx, tenantID, "user.remove_role", userUUID, auditlog.Change{After: map[string]any{"role_id": roleUUID.String()}})
		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "remove user role failed")
		return nil, err
	}

	span.SetStatus(codes.Ok, "")
	s.invalidateUserCache(ctx, userWithRoles.UserIdentities)
	// Revoke all active sessions so the permission change takes effect immediately.
	s.endSessionsAfterRoleChange(ctx, userWithRoles.UserID)
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:     tenantID,
		TargetUserID: &userWithRoles.UserID,
		IPAddress:    middleware.ClientIPFromContext(ctx),
		UserAgent:    ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:     authevent.AuthEventCategoryAuthz,
		EventType:    authevent.AuthEventTypePrivilegePermissionsChanged,
		Severity:     authevent.AuthEventSeverityInfo,
		Result:       authevent.AuthEventResultSuccess,
		Description:  ptr.Ptr(fmt.Sprintf("Role removed from user: %s", userWithRoles.Username)),
	})

	return toUserServiceDataResult(userWithRoles), nil
}

func (s *userService) GetUserRoles(ctx context.Context, userUUID uuid.UUID, tenantID int64, filter GetUserRolesFilter) ([]RoleServiceDataResult, int64, error) {
	ctx, span := tracer.Start(ctx, "user.getUserRoles")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()))

	user, err := s.userRepo.FindByUUID(ctx, userUUID, "UserIdentities")
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found")
		return nil, 0, apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	if !userHasTenantAccess(user, tenantID) {
		span.SetStatus(codes.Error, "user not found")
		return nil, 0, apperror.NewNotFound("user")
	}

	filter.UserID = user.UserID
	result, err := s.userRepo.FindRolesPaginated(ctx, filter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get user roles failed")
		return nil, 0, err
	}

	roles := make([]RoleServiceDataResult, len(result.Data))
	for i, role := range result.Data {
		roles[i] = *toRoleServiceDataResult(&role)
	}

	span.SetStatus(codes.Ok, "")
	return roles, result.Total, nil
}

func toRoleServiceDataResult(role *Role) *RoleServiceDataResult {
	if role == nil {
		return nil
	}
	return &RoleServiceDataResult{
		RoleUUID:    role.RoleUUID,
		Name:        role.Name,
		Description: role.Description,
		IsDefault:   role.IsDefault,
		IsSystem:    role.IsSystem,
		Status:      role.Status,
		CreatedAt:   role.CreatedAt,
		UpdatedAt:   role.UpdatedAt,
	}
}

func (s *userService) GrantRoleByName(ctx context.Context, userUUID uuid.UUID, tenantID int64, roleName string) error {
	ctx, span := tracer.Start(ctx, "user.grantRoleByName")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("tenant.id", tenantID), attribute.String("role.name", roleName))

	user, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil || user == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found")
		return apperror.OnMiss(err, apperror.NewNotFound("user"))
	}

	// Find the user's record in the target tenant (may differ from source userID).
	targetUser, err := s.userRepo.FindByEmailAndTenantID(ctx, user.Email, tenantID)
	if err != nil || targetUser == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "user not found in target tenant")
		return apperror.OnMiss(err, apperror.NewNotFoundWithReason("user not found in target tenant"))
	}

	granted := false
	txErr := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		role, txErr := s.roleRepo.FindByNameAndTenantID(txCtx, roleName, tenantID)
		if txErr != nil || role == nil {
			if txErr != nil {
				return txErr
			}
			return apperror.OnMiss(txErr, apperror.NewNotFoundWithReason("role '"+roleName+"' not found in tenant"))
		}

		existing, txErr := s.userRoleRepo.FindByUserIDAndRoleID(txCtx, targetUser.UserID, role.RoleID)
		if txErr != nil {
			return txErr
		}
		if existing != nil {
			span.SetStatus(codes.Ok, "")
			return nil
		}

		if _, txErr := s.userRoleRepo.Create(txCtx, &UserRole{
			UserID: targetUser.UserID,
			RoleID: role.RoleID,
		}); txErr != nil {
			return txErr
		}

		granted = true
		return nil
	})
	if txErr != nil {
		return txErr
	}

	// Propagate the grant the same way AssignUserRoles and RemoveUserRole do.
	// Without this the new role sat behind the cached user context and existing
	// access tokens, so a tenant ownership transfer — which routes through here to
	// grant super-admin — took up to the cache TTL (~10 minutes) to actually
	// apply. A privilege change that is not visible is a privilege change that has
	// not happened. Only on an actual grant: the already-assigned early return
	// must stay a no-op rather than signing the user out for nothing.
	if granted {
		// Re-read with identities: the cache is keyed by identity sub, so without
		// them there is nothing to invalidate. FindByEmailAndTenantID takes no
		// preloads.
		if withIdentities, ferr := s.userRepo.FindByUUID(ctx, targetUser.UserUUID, "UserIdentities"); ferr == nil && withIdentities != nil {
			s.invalidateUserCache(ctx, withIdentities.UserIdentities)
		}
		s.endSessionsAfterRoleChange(ctx, targetUser.UserID)
	}

	span.SetStatus(codes.Ok, "")
	return nil
}

// MayGrantRole implements UserService. A role that somebody holds, or could
// assign to a user directly: user:update, and every elevated permission the
// role carries (assertCanGrantRoles). Anything less would let an invitation or
// a registration flow confer more than its author can.
func (s *userService) MayGrantRole(ctx context.Context, userID, tenantID, roleID int64) (bool, error) {
	ur, err := s.userRoleRepo.FindByUserIDAndRoleID(ctx, userID, roleID)
	if err != nil || ur != nil {
		return ur != nil, err
	}
	held, err := s.userRepo.EffectivePermissions(ctx, userID, tenantID)
	if err != nil {
		return false, err
	}
	if !slices.Contains(shared.PermissionNames(held), "user:update") {
		return false, nil
	}
	role, err := s.roleRepo.FindByID(ctx, roleID, "RolePermissions.Permission")
	if err != nil || role == nil {
		return false, err
	}
	granting := make([]shared.PermissionRef, len(role.RolePermissions))
	for i, rp := range role.RolePermissions {
		granting[i] = shared.PermissionRef{ID: rp.Permission.PermissionID, Name: rp.Permission.Name}
	}
	return shared.FirstUnheldElevatedPermissionRef(granting, held) == "", nil
}

// EmailTaken implements UserService.
func (s *userService) EmailTaken(ctx context.Context, tenantID int64, email string) (bool, error) {
	u, err := s.userRepo.FindByEmailAndTenantID(ctx, email, tenantID)
	return u != nil, err
}

// endSessionsAfterRoleChange signs the user out so tokens that carry the old
// roles stop. The role change is already committed, so a failure is only logged.
func (s *userService) endSessionsAfterRoleChange(ctx context.Context, userID int64) {
	if s.userTokenRepo == nil {
		return
	}
	if err := s.userTokenRepo.RevokeAllSessionsByUserID(ctx, userID); err != nil {
		slog.ErrorContext(ctx, "a role change could not end the user's sessions; tokens with the old roles stay valid until they expire",
			"user_id", userID, "error", err)
	}
}
