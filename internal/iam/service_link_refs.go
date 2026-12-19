package iam

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// The reads below answer another domain that is about to link to an iam row
// in tenantID (ADR-0005). Another tenant's row answers like a missing one, so
// the caller cannot tell them apart (TST-013).

// APIIDInTenant implements APIService; 0, nil means no such API in tenantID.
func (s *apiService) APIIDInTenant(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (int64, error) {
	api, err := s.apiRepo.FindByUUID(ctx, apiUUID)
	if err != nil || api == nil || api.TenantID != tenantID {
		return 0, err
	}
	return api.APIID, nil
}

// PermissionInTenant implements PermissionService; nil, nil means no such
// permission in tenantID.
func (s *permissionService) PermissionInTenant(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*shared.APIPermissionRef, error) {
	p, err := s.permissionRepo.FindByUUID(ctx, permissionUUID)
	if err != nil || p == nil || p.TenantID != tenantID {
		return nil, err
	}
	return &shared.APIPermissionRef{PermissionID: p.PermissionID, APIID: p.APIID, Name: p.Name}, nil
}

// RoleIDInTenant implements RoleService; 0, nil means no such role in tenantID.
func (s *roleService) RoleIDInTenant(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (int64, error) {
	role, err := s.roleRepo.FindByUUID(ctx, roleUUID)
	if err != nil || role == nil || role.TenantID != tenantID {
		return 0, err
	}
	return role.RoleID, nil
}
