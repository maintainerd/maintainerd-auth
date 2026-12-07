package iam

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// ActiveNonSystemRoles implements RoleService.
func (s *roleService) ActiveNonSystemRoles(ctx context.Context, tenantID int64, roleIDs []int64) ([]shared.RoleRef, error) {
	roles, err := s.roleRepo.FindActiveNonSystemByIDs(ctx, tenantID, roleIDs)
	if err != nil {
		return nil, err
	}
	refs := make([]shared.RoleRef, len(roles))
	for i, r := range roles {
		refs[i] = shared.RoleRef{RoleID: r.RoleID, TenantID: r.TenantID, Name: r.Name}
	}
	return refs, nil
}

// PermissionNamesByRoleID implements RoleService.
func (s *roleService) PermissionNamesByRoleID(ctx context.Context, roleID int64) ([]string, error) {
	return s.rolePermissionRepo.FindPermissionNamesByRoleID(ctx, roleID)
}
