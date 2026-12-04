package client

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type ClientRoleRepository interface {
	BaseRepositoryMethods[ClientRole]
	WithTx(tx *gorm.DB) ClientRoleRepository
	AssignRole(ctx context.Context, clientID int64, roleID int64, createdBy *int64) (*ClientRole, error)
	RemoveRole(ctx context.Context, clientID int64, roleID int64) error
	ListRoles(ctx context.Context, clientID int64) ([]ClientRole, error)
}

type clientRoleRepository struct {
	*BaseRepository[ClientRole]
}

func NewClientRoleRepository(db *gorm.DB) ClientRoleRepository {
	return &clientRoleRepository{
		BaseRepository: database.NewBaseRepository[ClientRole](db, "client_role_uuid", "client_role_id"),
	}
}

func (r *clientRoleRepository) WithTx(tx *gorm.DB) ClientRoleRepository {
	return &clientRoleRepository{
		BaseRepository: database.NewBaseRepository[ClientRole](tx, "client_role_uuid", "client_role_id"),
	}
}

func (r *clientRoleRepository) AssignRole(ctx context.Context, clientID int64, roleID int64, createdBy *int64) (*ClientRole, error) {
	cr := &ClientRole{
		ClientID:  clientID,
		RoleID:    roleID,
		CreatedBy: createdBy,
	}
	if err := r.DB().WithContext(ctx).Create(cr).Error; err != nil {
		return nil, err
	}
	return cr, nil
}

func (r *clientRoleRepository) RemoveRole(ctx context.Context, clientID int64, roleID int64) error {
	return r.DB().WithContext(ctx).
		Where("client_id = ? AND role_id = ?", clientID, roleID).
		Delete(&ClientRole{}).Error
}

func (r *clientRoleRepository) ListRoles(ctx context.Context, clientID int64) ([]ClientRole, error) {
	var roles []ClientRole
	err := r.DB().WithContext(ctx).
		Where("client_id = ?", clientID).
		Preload("Role").
		Find(&roles).Error
	return roles, err
}
