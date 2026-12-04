package user

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// MembershipCandidateDTO is the minimum a member picker needs. It is
// deliberately not the full user projection: these are users from ANOTHER
// tenant (the system tenant) as far as most callers are concerned, so the
// response carries identity enough to choose a person and nothing more.
type MembershipCandidateDTO struct {
	UserUUID uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
	Fullname string    `json:"fullname,omitempty"`
}

// ListMembershipCandidates lists active SYSTEM-tenant users.
//
// tenant.CreateByUserUUID rejects any user whose home tenant is not the system
// tenant, and nothing exposed that set — so the console offered a picker of the
// caller's own tenant users, every one of which 403'd. This is the missing
// half.
//
// The system tenant is resolved server-side rather than taken as a parameter,
// so this cannot be pointed at an arbitrary tenant.
func (s *userService) ListMembershipCandidates(ctx context.Context, search *string, page, limit int) ([]MembershipCandidateDTO, int64, error) {
	ctx, span := tracer.Start(ctx, "user.listMembershipCandidates")
	defer span.End()

	systemTenant, err := s.tenantRepo.FindSystem(ctx)
	if err != nil {
		return nil, 0, apperror.NewInternal("failed to resolve the system tenant", err)
	}
	if systemTenant == nil {
		return nil, 0, apperror.NewNotFound("system tenant not found")
	}
	// tenant:member:create is seeded into every tenant, so the permission alone
	// let any customer tenant's admin enumerate the platform operators. Only a
	// system-tenant caller may add members (tenant.CreateByUserUUID), so only it
	// may list the pool.
	if root, err := middleware.IsRootActor(ctx); err != nil || !root {
		return nil, 0, apperror.NewForbidden("only system tenant administrators can list membership candidates")
	}

	result, err := s.userRepo.FindPaginated(ctx, UserRepositoryGetFilter{
		TenantID: &systemTenant.TenantID,
		Search:   search,
		Status:   []string{shared.StatusActive},
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		return nil, 0, err
	}

	out := make([]MembershipCandidateDTO, len(result.Data))
	for i := range result.Data {
		u := &result.Data[i]
		out[i] = MembershipCandidateDTO{
			UserUUID: u.UserUUID,
			Username: u.Username,
			Email:    u.Email,
			Fullname: profileFullname(u.Profile),
		}
	}

	span.SetStatus(codes.Ok, "")
	return out, result.Total, nil
}

func toTenantServiceDataResult(t *Tenant) *TenantServiceDataResult {
	if t == nil {
		return nil
	}
	return &TenantServiceDataResult{
		TenantID:    t.TenantID,
		TenantUUID:  t.TenantUUID,
		Name:        t.Name,
		DisplayName: t.DisplayName,
		Description: t.Description,
		// Tenant identifier was dropped; the DNS-safe name is the slug.
		Identifier: t.Name,
		Status:     t.Status,
		IsSystem:   t.IsSystem,
		Metadata:   t.Metadata,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
	}
}

func (s *userService) EnsureUserInTenant(ctx context.Context, userUUID uuid.UUID, targetTenantID int64) (int64, error) {
	ctx, span := tracer.Start(ctx, "user.ensureInTenant")
	defer span.End()
	span.SetAttributes(attribute.String("user.uuid", userUUID.String()), attribute.Int64("target.tenant.id", targetTenantID))

	source, err := s.userRepo.FindByUUID(ctx, userUUID)
	if err != nil || source == nil {
		if err != nil {
			span.RecordError(err)
		}
		span.SetStatus(codes.Error, "source user not found")
		return 0, apperror.NewNotFound("user not found")
	}

	existing, err := s.userRepo.FindByEmailAndTenantID(ctx, source.Email, targetTenantID)
	if err != nil {
		span.RecordError(err)
		return 0, apperror.NewInternal("failed to check user existence", err)
	}
	if existing != nil {
		// A same-email row is adopted only when it has proven the mailbox and is
		// active. Anyone can self-register the address unverified in the target
		// tenant; adopting that row would hand them the membership, and for an
		// owner the tenant's super-admin role (TEN-009).
		if !existing.IsEmailVerified || existing.Status != shared.StatusActive {
			span.SetStatus(codes.Error, "unverified same-email account in target tenant")
			return 0, apperror.NewConflict("an unverified or inactive account with this email already exists in the target tenant; verify or remove it first")
		}
		span.SetStatus(codes.Ok, "")
		return existing.UserID, nil
	}

	existingUsername, err := s.userRepo.FindByUsernameAndTenantID(ctx, source.Username, targetTenantID)
	if err != nil {
		span.RecordError(err)
		return 0, apperror.NewInternal("failed to check username", err)
	}
	if existingUsername != nil && existingUsername.UserUUID != source.UserUUID {
		span.SetStatus(codes.Error, "username taken in target tenant")
		return 0, apperror.NewConflict("username '" + source.Username + "' is already taken in the target tenant")
	}

	var copiedUser *User
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txUserRepo := s.userRepo.WithTx(tx)
		txUserIdentityRepo := s.userIdentityRepo.WithTx(tx)
		txUserRoleRepo := s.userRoleRepo.WithTx(tx)
		txRoleRepo := s.roleRepo.WithTx(tx)

		// Look up the target tenant's default identity provider and client.
		var idp IdentityProvider
		if txErr := tx.Where("tenant_id = ? AND is_system = ?",
			targetTenantID, true).First(&idp).Error; txErr != nil {
			span.SetStatus(codes.Error, "identity provider not found in target tenant")
			return apperror.NewInternal("failed to find identity provider in target tenant", txErr)
		}

		var defaultClient Client
		if txErr := tx.Where("tenant_id = ? AND is_system = ?",
			targetTenantID, true).First(&defaultClient).Error; txErr != nil {
			span.SetStatus(codes.Error, "system client not found in target tenant")
			return apperror.NewInternal("failed to find system client in target tenant", txErr)
		}

		// No password: one credential must not open two tenants (MTN-006).
		// The copy signs in through a set-password link or federation.
		copied := &User{
			TenantID:        targetTenantID,
			Username:        source.Username,
			Email:           source.Email,
			Phone:           source.Phone,
			IsEmailVerified: source.IsEmailVerified,
			IsPhoneVerified: source.IsPhoneVerified,
			Status:          shared.StatusActive,
		}

		created, txErr := txUserRepo.Create(ctx, copied)
		if txErr != nil {
			return txErr
		}
		copiedUser = created

		identity := &UserIdentity{
			TenantID:           targetTenantID,
			UserID:             created.UserID,
			IdentityProviderID: idp.IdentityProviderID,
			Provider:           shared.ProviderMaintainerd,
			Sub:                uuid.New().String(),
			Metadata:           datatypes.JSON([]byte(`{}`)),
		}
		if _, txErr := txUserIdentityRepo.Create(ctx, identity); txErr != nil {
			return txErr
		}

		defaultRole, txErr := txRoleRepo.FindByNameAndTenantID(ctx, shared.RoleRegistered, targetTenantID)
		if txErr != nil || defaultRole == nil {
			if txErr != nil {
				return txErr
			}
			span.SetStatus(codes.Error, "default role not found in target tenant")
			return apperror.NewInternal("default role not found in target tenant", nil)
		}

		if _, txErr := txUserRoleRepo.Create(ctx, &UserRole{
			UserID: created.UserID,
			RoleID: defaultRole.RoleID,
		}); txErr != nil {
			return txErr
		}

		var sourceProfile Profile
		if txErr := tx.Where("user_id = ? AND is_default = ?", source.UserID, true).First(&sourceProfile).Error; txErr == nil {
			copiedProfile := &Profile{
				UserID:      created.UserID,
				FirstName:   sourceProfile.FirstName,
				MiddleName:  sourceProfile.MiddleName,
				LastName:    sourceProfile.LastName,
				DisplayName: sourceProfile.DisplayName,
				Birthdate:   sourceProfile.Birthdate,
				Gender:      sourceProfile.Gender,
				ProfileURL:  sourceProfile.ProfileURL,
				Metadata:    sourceProfile.Metadata,
			}
			if txErr := tx.Create(copiedProfile).Error; txErr != nil {
				return txErr
			}
		}

		return nil
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "user copy failed")
		return 0, apperror.NewInternal("failed to copy user to target tenant", err)
	}

	span.SetStatus(codes.Ok, "")
	return copiedUser.UserID, nil
}
