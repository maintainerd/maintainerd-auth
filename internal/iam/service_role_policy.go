package iam

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/codes"
)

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
	ctx, span := tracer.Start(ctx, "role.changePolicy")
	defer span.End()
	if s.policyRepo == nil || s.rolePolicyRepo == nil {
		return apperror.NewInternal("role policies are not wired", nil)
	}

	action, eventType := "role.detach_policy", event.EventTypeIAMRolePolicyDetached
	if attach {
		action, eventType = "role.attach_policy", event.EventTypeIAMRolePolicyAttached
	}
	var roleName string
	var roleRef uuid.UUID
	var changed bool
	// change attaches or detaches; an idempotent no-op is still audited.
	change := func(txCtx context.Context) error {
		changed = false
		role, err := s.roleRepo.FindByUUID(txCtx, roleUUID)
		if err != nil {
			return err
		}
		if role == nil || role.TenantID != tenantID {
			return apperror.NewNotFound("role")
		}
		if role.IsSystem {
			return apperror.NewValidation("system role is not allowed to be updated")
		}
		roleName, roleRef = role.Name, role.RoleUUID
		policy, err := s.policyRepo.FindByUUIDAndTenantID(txCtx, policyUUID, tenantID)
		if err != nil {
			return err
		}
		if policy == nil {
			return apperror.NewNotFound("policy")
		}
		existing, err := s.rolePolicyRepo.FindByRoleAndPolicy(txCtx, role.RoleID, policy.PolicyID)
		if err != nil {
			return err
		}
		if !attach {
			if existing == nil {
				return nil
			}
			changed = true
			return s.rolePolicyRepo.DeleteByRoleAndPolicy(txCtx, role.RoleID, policy.PolicyID)
		}
		if existing != nil {
			return nil
		}
		if err := assertPolicyWithinActorAuthority(txCtx, s.actors, actorUserID, tenantID, policy.Document); err != nil {
			return err
		}
		changed = true
		_, err = s.rolePolicyRepo.Create(txCtx, &RolePolicy{RoleID: role.RoleID, PolicyID: policy.PolicyID})
		return err
	}
	err := database.RunInTx(ctx, s.db, func(txCtx context.Context) error {
		if err := change(txCtx); err != nil {
			return err
		}
		// Emitted in the transaction, so the event exists exactly when the change
		// commits: every holder's decisions changed, and caches must hear it (IAM-032).
		if changed && s.eventService != nil {
			if _, err := s.eventService.Emit(txCtx, event.NewIntegrationEvent(eventType, 1, tenantID).
				SetActor(&actorUserID).SetSubject(&roleRef, "role")); err != nil {
				return err
			}
		}
		s.recordRole(txCtx, tenantID, action, roleUUID, auditlog.Change{After: map[string]any{"role_id": roleUUID.String(), "policy_id": policyUUID.String()}})
		return nil
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "change role policy failed")
		return err
	}

	s.logRolePolicyChange(ctx, tenantID, actorUserID, attach, roleName)
	s.authzInvalidator.InvalidatePolicySets(ctx)
	span.SetStatus(codes.Ok, "")
	return nil
}

// logRolePolicyChange writes the auth-event line for a committed attach or detach.
func (s *roleService) logRolePolicyChange(ctx context.Context, tenantID, actorUserID int64, attach bool, roleName string) {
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
}

// ListPolicies lists the policies attached to a role. The role must belong to
// tenantID; another tenant's role reads as not found (MTN-020).
func (s *roleService) ListPolicies(ctx context.Context, roleUUID uuid.UUID, tenantID int64) ([]PolicyServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.listPolicies")
	defer span.End()
	if s.rolePolicyRepo == nil {
		return nil, apperror.NewInternal("role policies are not wired", nil)
	}
	role, err := s.roleRepo.FindByUUID(ctx, roleUUID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	if role == nil || role.TenantID != tenantID {
		return nil, apperror.NewNotFound("role")
	}
	policies, err := s.rolePolicyRepo.FindPoliciesByRoleID(ctx, role.RoleID, tenantID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	out := make([]PolicyServiceDataResult, 0, len(policies))
	for _, p := range policies {
		out = append(out, PolicyServiceDataResult{
			PolicyUUID: p.PolicyUUID, Name: p.Name, Description: p.Description, Document: p.Document,
			Version: p.Version, Status: p.Status, IsSystem: p.IsSystem, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		})
	}
	span.SetStatus(codes.Ok, "")
	return out, nil
}

// ListRolesByPolicy lists the roles a policy of tenantID is attached to.
func (s *roleService) ListRolesByPolicy(ctx context.Context, policyUUID uuid.UUID, tenantID int64) ([]RoleServiceDataResult, error) {
	ctx, span := tracer.Start(ctx, "role.listByPolicy")
	defer span.End()
	if s.policyRepo == nil || s.rolePolicyRepo == nil {
		return nil, apperror.NewInternal("role policies are not wired", nil)
	}
	policy, err := s.policyRepo.FindByUUIDAndTenantID(ctx, policyUUID, tenantID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	if policy == nil {
		return nil, apperror.NewNotFound("policy")
	}
	roles, err := s.rolePolicyRepo.FindRolesByPolicyID(ctx, policy.PolicyID, tenantID)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	out := make([]RoleServiceDataResult, 0, len(roles))
	for _, r := range roles {
		out = append(out, RoleServiceDataResult{
			RoleUUID: r.RoleUUID, Name: r.Name, Description: r.Description, IsDefault: r.IsDefault,
			IsSystem: r.IsSystem, Status: r.Status, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
	}
	span.SetStatus(codes.Ok, "")
	return out, nil
}
