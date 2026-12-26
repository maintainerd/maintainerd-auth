package client

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

func (s *clientService) AssignClientRole(ctx context.Context, ClientUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*ClientRole, error) {
	// The actor id is also the created_by stamp: the handler used to pass nil, so
	// every client-role grant was recorded with no author.
	actorID, err := s.requireActorTenantAccess(ctx, actorUserUUID, tenantID)
	if err != nil {
		return nil, err
	}

	// 404, not 403: a distinct "belongs to another tenant" answer confirms the UUID
	// exists, which turns these endpoints into an existence oracle across tenants.
	// A miss and another tenant's row answer the same "<entity> not found".
	client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil || client == nil {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("client"))
	}

	roleID, err := s.roles.RoleIDInTenant(ctx, roleUUID, tenantID)
	if err != nil || roleID == 0 {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("role"))
	}

	// A deactivated role can no longer be assigned (IAM-035). Fail closed when
	// its status cannot be read.
	active, err := s.roles.RoleIsActive(ctx, roleID)
	if err != nil {
		return nil, apperror.NewInternal("could not resolve the role's status", err)
	}
	if !active {
		return nil, apperror.NewValidation("role is inactive and cannot be assigned")
	}

	// Granting a role grants everything in it, so the role's contents — not the
	// role itself — are what the actor must already hold.
	conferred, err := s.roles.RolePermissionRefs(ctx, roleID)
	if err != nil {
		// Fail CLOSED: an unreadable role must not be treated as an empty one.
		return nil, apperror.NewInternal("could not resolve the permissions this role grants", err)
	}
	if err := s.assertClientGrantWithinActorAuthority(ctx, actorID, tenantID, conferred); err != nil {
		return nil, err
	}

	var assigned *ClientRole
	err = s.audit.InTx(ctx, func(ctx context.Context) error {
		var err error
		if assigned, err = s.clientRoleRepo.AssignRole(ctx, client.ClientID, roleID, &actorID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "assign_role", "client", ClientUUID, auditlog.Change{After: map[string]any{"role_id": roleUUID.String()}})
		return nil
	})
	return assigned, err
}

func (s *clientService) RemoveClientRole(ctx context.Context, ClientUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) error {
	if _, err := s.requireActorTenantAccess(ctx, actorUserUUID, tenantID); err != nil {
		return err
	}

	client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil || client == nil {
		return apperror.OnMiss(err, apperror.NewNotFound("client"))
	}

	// The tenant check was missing entirely here: a role UUID from another tenant
	// reached RemoveRole, and the differing response revealed that it exists.
	roleID, err := s.roles.RoleIDInTenant(ctx, roleUUID, tenantID)
	if err != nil || roleID == 0 {
		return apperror.OnMiss(err, apperror.NewNotFound("role"))
	}

	return s.audit.InTx(ctx, func(ctx context.Context) error {
		if err := s.clientRoleRepo.RemoveRole(ctx, client.ClientID, roleID); err != nil {
			return err
		}
		s.record(ctx, tenantID, "remove_role", "client", ClientUUID, auditlog.Change{After: map[string]any{"role_id": roleUUID.String()}})
		return nil
	})
}

func (s *clientService) ListClientRoles(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) ([]ClientRole, error) {
	client, err := s.clientRepo.FindByUUID(ctx, ClientUUID)
	// Another tenant's client answers like a missing one (TST-013).
	if err != nil || client == nil || client.TenantID != tenantID {
		return nil, apperror.OnMiss(err, apperror.NewNotFound("client"))
	}

	return s.clientRoleRepo.ListRoles(ctx, client.ClientID)
}
