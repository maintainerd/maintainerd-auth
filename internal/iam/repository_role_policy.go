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
	WithTx(tx *gorm.DB) RolePolicyRepository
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
}

type rolePolicyRepository struct {
	*BaseRepository[RolePolicy]
}

func NewRolePolicyRepository(db *gorm.DB) RolePolicyRepository {
	return &rolePolicyRepository{
		BaseRepository: database.NewBaseRepository[RolePolicy](db, "role_policy_uuid", "role_policy_id"),
	}
}

func (r *rolePolicyRepository) WithTx(tx *gorm.DB) RolePolicyRepository {
	return &rolePolicyRepository{BaseRepository: r.BaseRepository.WithTx(tx)}
}

func (r *rolePolicyRepository) FindByRoleAndPolicy(ctx context.Context, roleID, policyID int64) (*RolePolicy, error) {
	var rp RolePolicy
	err := r.DB().WithContext(ctx).Where("role_id = ? AND policy_id = ?", roleID, policyID).First(&rp).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rp, nil
}

func (r *rolePolicyRepository) DeleteByRoleAndPolicy(ctx context.Context, roleID, policyID int64) error {
	return r.DB().WithContext(ctx).Where("role_id = ? AND policy_id = ?", roleID, policyID).Delete(&RolePolicy{}).Error
}

func (r *rolePolicyRepository) CountByPolicyID(ctx context.Context, policyID int64) (int64, error) {
	var n int64
	err := r.DB().WithContext(ctx).Model(&RolePolicy{}).Where("policy_id = ?", policyID).Count(&n).Error
	return n, err
}

func (r *rolePolicyRepository) FindPoliciesByUserUUID(ctx context.Context, userUUID uuid.UUID, tenantID int64) ([]Policy, error) {
	var policies []Policy
	err := r.DB().WithContext(ctx).Table("policies").
		Distinct("policies.*").
		Joins("JOIN role_policies ON role_policies.policy_id = policies.policy_id").
		Joins("JOIN roles ON roles.role_id = role_policies.role_id AND roles.status = ? AND roles.deleted_at IS NULL", shared.StatusActive).
		Joins("JOIN user_roles ON user_roles.role_id = roles.role_id").
		Joins("JOIN users ON users.user_id = user_roles.user_id AND users.status = ? AND users.deleted_at IS NULL", shared.StatusActive).
		Where("users.user_uuid = ?", userUUID).Scopes(database.TenantScopeOn("users", tenantID), database.TenantScopeOn("policies", tenantID)).
		Find(&policies).Error
	return policies, err
}

func (r *rolePolicyRepository) FindPoliciesByRoleID(ctx context.Context, roleID, tenantID int64) ([]Policy, error) {
	var policies []Policy
	err := r.DB().WithContext(ctx).Table("policies").
		Joins("JOIN role_policies ON role_policies.policy_id = policies.policy_id").
		Where("role_policies.role_id = ? AND policies.deleted_at IS NULL", roleID).
		Scopes(database.TenantScopeOn("policies", tenantID)).
		Order("policies.name").
		Find(&policies).Error
	return policies, err
}

func (r *rolePolicyRepository) FindRolesByPolicyID(ctx context.Context, policyID, tenantID int64) ([]Role, error) {
	var roles []Role
	err := r.DB().WithContext(ctx).Table("roles").
		Joins("JOIN role_policies ON role_policies.role_id = roles.role_id").
		Where("role_policies.policy_id = ? AND roles.deleted_at IS NULL", policyID).
		Scopes(database.TenantScopeOn("roles", tenantID)).
		Order("roles.name").
		Find(&roles).Error
	return roles, err
}
