package iam

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// RolePolicyRepository persists role_policies and resolves a user's policies
// through the roles they hold (IAM-008).
type RolePolicyRepository interface {
	BaseRepositoryMethods[RolePolicy]
	FindByRoleAndPolicy(ctx context.Context, roleID, policyID int64) (*RolePolicy, error)
	DeleteByRoleAndPolicy(ctx context.Context, roleID, policyID int64) error
	// CountByPolicyID reports how many roles a policy is attached to.
	CountByPolicyID(ctx context.Context, policyID int64) (int64, error)
	// FindPoliciesByRoleID lists the policies attached to a role (UIX-007).
	FindPoliciesByRoleID(ctx context.Context, roleID, tenantID int64) ([]Policy, error)
	// FindRolesByPolicyID lists the roles a policy is attached to (UIX-007).
	FindRolesByPolicyID(ctx context.Context, policyID, tenantID int64) ([]Role, error)
	// FindPoliciesByUserUUID returns the policies attached to the ACTIVE roles
	// an ACTIVE user of tenantID holds. A user of another tenant, or an inactive
	// or deleted user or role, contributes nothing.
	FindPoliciesByUserUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]Policy, error)
	// FindRoleGrantsByUserUUID returns the ACTIVE permissions, on ACTIVE APIs,
	// that the ACTIVE roles of an ACTIVE user of tenantID hold: the RBAC grants
	// a token's `permissions` claim is built from (IAM-029), each with its API's
	// service name and the tenant slug that place it in the MRN space.
	FindRoleGrantsByUserUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]RoleGrant, error)
}

// RoleGrant is one permission a user holds through a role (IAM-029).
type RoleGrant struct {
	Permission string
	Service    string
	Tenant     string
}

type rolePolicyRepository struct {
	*BaseRepository[RolePolicy]
}

func NewRolePolicyRepository(db *gorm.DB) RolePolicyRepository {
	return &rolePolicyRepository{
		BaseRepository: database.NewBaseRepository[RolePolicy](db, "role_policy_uuid", "role_policy_id"),
	}
}

func (r *rolePolicyRepository) FindByRoleAndPolicy(ctx context.Context, roleID, policyID int64) (*RolePolicy, error) {
	var rp RolePolicy
	err := r.Conn(ctx).Where("role_id = ? AND policy_id = ?", roleID, policyID).First(&rp).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rp, nil
}

func (r *rolePolicyRepository) DeleteByRoleAndPolicy(ctx context.Context, roleID, policyID int64) error {
	return r.Conn(ctx).Where("role_id = ? AND policy_id = ?", roleID, policyID).Delete(&RolePolicy{}).Error
}

func (r *rolePolicyRepository) CountByPolicyID(ctx context.Context, policyID int64) (int64, error) {
	var n int64
	err := r.Conn(ctx).Model(&RolePolicy{}).Where("policy_id = ?", policyID).Count(&n).Error
	return n, err
}

func (r *rolePolicyRepository) FindPoliciesByUserUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]Policy, error) {
	var policies []Policy
	err := r.Conn(ctx).Table("policies").
		Distinct("policies.*").
		Joins("JOIN role_policies ON role_policies.policy_id = policies.policy_id").
		Joins("JOIN roles ON roles.role_id = role_policies.role_id AND roles.status = ? AND roles.deleted_at IS NULL", shared.StatusActive).
		Joins("JOIN user_roles ON user_roles.role_id = roles.role_id").
		Joins("JOIN users ON users.user_id = user_roles.user_id AND users.status = ? AND users.deleted_at IS NULL", shared.StatusActive).
		Where("users.user_uuid = ?", userUUID).Scopes(database.TenantScopeOn("users", tenantID), database.TenantScopeOn("policies", tenantID)).
		Find(&policies).Error
	return policies, err
}

func (r *rolePolicyRepository) FindRoleGrantsByUserUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]RoleGrant, error) {
	var grants []RoleGrant
	// Every row is filtered explicitly: a raw Table query gets no soft-delete
	// scope, and a deleted or inactive link must grant nothing.
	err := r.Conn(ctx).Table("permissions").
		Select("DISTINCT permissions.name AS permission, services.name AS service, tenants.name AS tenant").
		Joins("JOIN apis ON apis.api_id = permissions.api_id AND apis.status = ? AND apis.deleted_at IS NULL", shared.StatusActive).
		Joins("JOIN services ON services.service_id = apis.service_id AND services.deleted_at IS NULL").
		Joins("JOIN role_permissions ON role_permissions.permission_id = permissions.permission_id").
		Joins("JOIN roles ON roles.role_id = role_permissions.role_id AND roles.status = ? AND roles.deleted_at IS NULL", shared.StatusActive).
		Joins("JOIN user_roles ON user_roles.role_id = roles.role_id").
		Joins("JOIN users ON users.user_id = user_roles.user_id AND users.status = ? AND users.deleted_at IS NULL", shared.StatusActive).
		Joins("JOIN tenants ON tenants.tenant_id = users.tenant_id").
		Where("users.user_uuid = ? AND permissions.status = ? AND permissions.deleted_at IS NULL", userUUID, shared.StatusActive).
		Scopes(database.TenantScopeOn("users", tenantID), database.TenantScopeOn("roles", tenantID),
			database.TenantScopeOn("permissions", tenantID), database.TenantScopeOn("apis", tenantID)).
		Order("permission, service").
		Scan(&grants).Error
	return grants, err
}

func (r *rolePolicyRepository) FindPoliciesByRoleID(ctx context.Context, roleID, tenantID int64) ([]Policy, error) {
	var policies []Policy
	err := r.Conn(ctx).Table("policies").
		Joins("JOIN role_policies ON role_policies.policy_id = policies.policy_id").
		Where("role_policies.role_id = ? AND policies.deleted_at IS NULL", roleID).
		Scopes(database.TenantScopeOn("policies", tenantID)).
		Order("policies.name").
		Find(&policies).Error
	return policies, err
}

func (r *rolePolicyRepository) FindRolesByPolicyID(ctx context.Context, policyID, tenantID int64) ([]Role, error) {
	var roles []Role
	err := r.Conn(ctx).Table("roles").
		Joins("JOIN role_policies ON role_policies.role_id = roles.role_id").
		Where("role_policies.policy_id = ? AND roles.deleted_at IS NULL", policyID).
		Scopes(database.TenantScopeOn("roles", tenantID)).
		Order("roles.name").
		Find(&roles).Error
	return roles, err
}
