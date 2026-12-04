package client

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

func (s *clientService) AssignClientRole(ctx context.Context, ClientUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) (*ClientRole, error) {
	// The actor id is also the created_by stamp: the handler used to pass nil, so
	// every client-role grant was recorded with no author.
	actorID, err := s.requireActorTenantAccess(ctx, nil, actorUserUUID, tenantID)
	if err != nil {
		return nil, err
	}

	// 404, not 403: a distinct "belongs to another tenant" answer confirms the UUID
	// exists, which turns these endpoints into an existence oracle across tenants.
	// Every other client mutation already answers "not found or access denied".
	client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil || client == nil {
		return nil, apperror.NewNotFoundWithReason("client not found or access denied")
	}

	role, err := s.roleRepo.FindByUUID(ctx, roleUUID)
	if err != nil || role == nil || role.TenantID != tenantID {
		return nil, apperror.NewNotFoundWithReason("role not found or access denied")
	}

	// Granting a role grants everything in it, so the role's contents — not the
	// role itself — are what the actor must already hold.
	if s.grantAuthorityRepo == nil {
		return nil, apperror.NewInternal("could not resolve the permissions this role grants", nil)
	}
	conferred, err := s.grantAuthorityRepo.RolePermissions(ctx, role.RoleID)
	if err != nil {
		// Fail CLOSED: an unreadable role must not be treated as an empty one.
		return nil, apperror.NewInternal("could not resolve the permissions this role grants", err)
	}
	if err := s.assertClientGrantWithinActorAuthority(ctx, nil, actorID, tenantID, conferred); err != nil {
		return nil, err
	}

	return s.clientRoleRepo.AssignRole(ctx, client.ClientID, role.RoleID, &actorID)
}

func (s *clientService) RemoveClientRole(ctx context.Context, ClientUUID uuid.UUID, roleUUID uuid.UUID, tenantID int64, actorUserUUID uuid.UUID) error {
	if _, err := s.requireActorTenantAccess(ctx, nil, actorUserUUID, tenantID); err != nil {
		return err
	}

	client, err := s.clientRepo.FindByUUIDAndTenantID(ctx, ClientUUID, tenantID)
	if err != nil || client == nil {
		return apperror.NewNotFoundWithReason("client not found or access denied")
	}

	// The tenant check was missing entirely here: a role UUID from another tenant
	// reached RemoveRole, and the differing response revealed that it exists.
	role, err := s.roleRepo.FindByUUID(ctx, roleUUID)
	if err != nil || role == nil || role.TenantID != tenantID {
		return apperror.NewNotFoundWithReason("role not found or access denied")
	}

	return s.clientRoleRepo.RemoveRole(ctx, client.ClientID, role.RoleID)
}

func (s *clientService) ListClientRoles(ctx context.Context, ClientUUID uuid.UUID, tenantID int64) ([]ClientRole, error) {
	client, err := s.clientRepo.FindByUUID(ctx, ClientUUID)
	// Another tenant's client answers like a missing one (TST-013).
	if err != nil || client == nil || client.TenantID != tenantID {
		return nil, apperror.NewNotFound("client not found")
	}

	return s.clientRoleRepo.ListRoles(ctx, client.ClientID)
}
