package iam

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

// SetRolePolicyRepositories wires role→policy attachment (IAM-008), setter
// pattern so NewRoleService callers and tests are unaffected. Without it the
// attach/detach calls fail closed.
func SetRolePolicyRepositories(svc RoleService, policies PolicyRepository, rolePolicies RolePolicyRepository) {
	if s, ok := svc.(*roleService); ok {
		s.policyRepo = policies
		s.rolePolicyRepo = rolePolicies
	}
}

// AttachPolicy attaches a policy to a role, making every user holding the role
// a principal of it. Same rules as attaching a policy to a service: both rows in
// the caller's tenant, and a human may attach only a policy whose elevated
// actions they hold themselves (IAM-002). A system role is never edited.
func (s *roleService) AttachPolicy(ctx context.Context, roleUUID, policyUUID uuid.UUID, tenantID, actorUserID int64) error {
	return s.changeRolePolicy(ctx, roleUUID, policyUUID, tenantID, actorUserID, true)
}

// DetachPolicy removes a policy from a role. Idempotent.
func (s *roleService) DetachPolicy(ctx context.Context, roleUUID, policyUUID uuid.UUID, tenantID, actorUserID int64) error {
	return s.changeRolePolicy(ctx, roleUUID, policyUUID, tenantID, actorUserID, false)
}

func (s *roleService) changeRolePolicy(ctx context.Context, roleUUID, policyUUID uuid.UUID, tenantID, actorUserID int64, attach bool) error {
	_, span := otel.Tracer("service").Start(ctx, "role.changePolicy")
	defer span.End()
	if s.policyRepo == nil || s.rolePolicyRepo == nil {
		return apperror.NewInternal("role policies are not wired", nil)
	}

	var roleName string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		role, err := s.roleRepo.WithTx(tx).FindByUUID(roleUUID)
		if err != nil {
			return err
		}
		if role == nil || role.TenantID != tenantID {
			return apperror.NewNotFoundWithReason("role not found or access denied")
		}
		if role.IsSystem {
			return apperror.NewValidation("system role is not allowed to be updated")
		}
		roleName = role.Name
		policy, err := s.policyRepo.WithTx(tx).FindByUUIDAndTenantID(policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFoundWithReason("policy not found or access denied")
		}
		repo := s.rolePolicyRepo.WithTx(tx)
		existing, err := repo.FindByRoleAndPolicy(role.RoleID, policy.PolicyID)
		if err != nil {
			return err
		}
		if !attach {
			if existing == nil {
				return nil
			}
			return repo.DeleteByRoleAndPolicy(role.RoleID, policy.PolicyID)
		}
		if existing != nil {
			return nil
		}
		if err := assertPolicyWithinActorAuthority(s.userRepo, actorUserID, tenantID, policy.Document); err != nil {
			return err
		}
		_, err = repo.Create(&RolePolicy{RoleID: role.RoleID, PolicyID: policy.PolicyID})
		return err
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "change role policy failed")
		return err
	}

	verb := "Policy detached from role"
	if attach {
		verb = "Policy attached to role"
	}
	s.authEventService.Log(ctx, authevent.AuthEventInput{
		TenantID:    tenantID,
		ActorUserID: &actorUserID,
		IPAddress:   middleware.ClientIPFromContext(ctx),
		UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
		Category:    authevent.AuthEventCategoryAuthz,
		EventType:   authevent.AuthEventTypeAuthzChange,
		Severity:    authevent.AuthEventSeverityInfo,
		Result:      authevent.AuthEventResultSuccess,
		Description: ptr.Ptr(verb + ": " + roleName),
	})
	span.SetStatus(codes.Ok, "")
	return nil
}
