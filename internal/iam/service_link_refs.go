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

// RoleIsActive implements RoleService: false for a deactivated or missing role.
func (s *roleService) RoleIsActive(ctx context.Context, roleID int64) (bool, error) {
	role, err := s.roleRepo.FindByID(ctx, roleID)
	if err != nil || role == nil {
		return false, err
	}
	return role.Status == shared.StatusActive, nil
}

// RolePermissionRefs implements RoleService: what attaching the role confers.
func (s *roleService) RolePermissionRefs(ctx context.Context, roleID int64) ([]shared.PermissionRef, error) {
	return s.rolePermissionRepo.FindPermissionRefsByRoleID(ctx, roleID)
}

// ServiceInTenant implements ServiceService; nil, nil means no such service in
// tenantID.
func (s *serviceService) ServiceInTenant(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*shared.ServiceRef, error) {
	svc, err := s.serviceRepo.FindByUUID(ctx, serviceUUID)
	if err != nil || svc == nil || svc.TenantID != tenantID {
		return nil, err
	}
	return &shared.ServiceRef{ServiceID: svc.ServiceID, Status: svc.Status, IsSystem: svc.IsSystem}, nil
}

// ServicePolicyDocuments implements ServiceService: what binding a client to
// the service confers.
func (s *serviceService) ServicePolicyDocuments(ctx context.Context, serviceID int64) ([][]byte, error) {
	return s.servicePolicyRepo.FindPolicyDocumentsByServiceID(ctx, serviceID)
}

// ServiceNameInTenant implements ServiceService; "" means no live service
// serviceID in tenantID.
func (s *serviceService) ServiceNameInTenant(ctx context.Context, serviceID, tenantID int64) (string, error) {
	return s.serviceRepo.FindNameByID(ctx, serviceID, tenantID)
}
