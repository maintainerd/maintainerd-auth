package client

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type ClientRoleRepository interface {
	BaseRepositoryMethods[ClientRole]
	AssignRole(ctx context.Context, clientID int64, roleID int64, createdBy *int64) (*ClientRole, error)
	RemoveRole(ctx context.Context, clientID int64, roleID int64) error
	ListRoles(ctx context.Context, clientID int64) ([]ClientRole, error)
	// FindInheritedPermissionNames lists the names of the active permissions
	// clientID inherits from its active roles; when audience is not empty, only
	// those of the active API it identifies.
	FindInheritedPermissionNames(ctx context.Context, clientID int64, audience string) ([]string, error)
}

type clientRoleRepository struct {
	*BaseRepository[ClientRole]
}

func NewClientRoleRepository(db *gorm.DB) ClientRoleRepository {
	return &clientRoleRepository{
		BaseRepository: database.NewBaseRepository[ClientRole](db, "client_role_uuid", "client_role_id"),
	}
}

func (r *clientRoleRepository) AssignRole(ctx context.Context, clientID int64, roleID int64, createdBy *int64) (*ClientRole, error) {
	cr := &ClientRole{
		ClientID:  clientID,
		RoleID:    roleID,
		CreatedBy: createdBy,
	}
	if err := r.Conn(ctx).Create(cr).Error; err != nil {
		return nil, err
	}
	return cr, nil
}

func (r *clientRoleRepository) RemoveRole(ctx context.Context, clientID int64, roleID int64) error {
	return r.Conn(ctx).
		Where("client_id = ? AND role_id = ?", clientID, roleID).
		Delete(&ClientRole{}).Error
}

func (r *clientRoleRepository) ListRoles(ctx context.Context, clientID int64) ([]ClientRole, error) {
	var roles []ClientRole
	err := r.Conn(ctx).
		Where("client_id = ?", clientID).
		Preload("Role").
		Find(&roles).Error
	return roles, err
}

func (r *clientRoleRepository) FindInheritedPermissionNames(ctx context.Context, clientID int64, audience string) ([]string, error) {
	// The roles table has to be joined even though role_id is already on
	// client_roles: without it nothing filters roles.deleted_at / roles.status,
	// so a soft-deleted or deactivated role kept granting every permission it
	// carried in every client_credentials token. client_roles has no deleted_at
	// of its own, so deleting the role IS the only way to revoke the grant. The
	// user path (user.ActorService.EffectivePermissions) filters the same columns.
	q := r.Conn(ctx).Model(&ClientRole{}).
		Select("DISTINCT p.name").
		Joins("JOIN roles r ON client_roles.role_id = r.role_id").
		Joins("JOIN role_permissions rp ON r.role_id = rp.role_id").
		Joins("JOIN permissions p ON rp.permission_id = p.permission_id").
		Where("client_roles.client_id = ?", clientID).
		Where("r.deleted_at IS NULL AND r.status = ?", shared.StatusActive).
		Where("p.deleted_at IS NULL AND p.status = ?", shared.StatusActive)
	if audience != "" {
		q = q.Joins("JOIN apis a ON p.api_id = a.api_id").
			Where("a.identifier = ? AND a.deleted_at IS NULL AND a.status = ?", audience, shared.StatusActive)
	}
	var names []string
	if err := q.Scan(&names).Error; err != nil {
		return nil, err
	}
	return names, nil
}
