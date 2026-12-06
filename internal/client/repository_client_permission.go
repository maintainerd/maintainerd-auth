package client

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type ClientPermissionRepository interface {
	BaseRepositoryMethods[ClientPermission]
	FindByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) (*ClientPermission, error)
	RemoveByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) error
	FindByClientAPIID(ctx context.Context, clientAPIID int64) ([]ClientPermission, error)
	// FindGrantedPermissionNames lists the names of the active permissions
	// granted to clientID directly, through client_permissions; when audience
	// is not empty, only those of the active API it identifies.
	FindGrantedPermissionNames(ctx context.Context, clientID int64, audience string) ([]string, error)
	// FindUserPermissionNamesForAudience lists, by name, the active
	// permissions userID holds through its active roles on tenantID's active
	// API apiAudience, when that API puts permissions in tokens; limited to
	// clientID's client_permissions on the API when it has any (IAM-012).
	FindUserPermissionNamesForAudience(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error)
}

type clientPermissionRepository struct {
	*BaseRepository[ClientPermission]
}

func NewClientPermissionRepository(db *gorm.DB) ClientPermissionRepository {
	return &clientPermissionRepository{
		BaseRepository: database.NewBaseRepository[ClientPermission](db, "client_permission_uuid", "client_permission_id"),
	}
}

func (r *clientPermissionRepository) FindByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) (*ClientPermission, error) {
	var clientPermission ClientPermission
	err := r.Conn(ctx).Where("client_api_id = ? AND permission_id = ?", clientAPIID, permissionID).First(&clientPermission).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &clientPermission, err
}

func (r *clientPermissionRepository) RemoveByClientAPIAndPermission(ctx context.Context, clientAPIID int64, permissionID int64) error {
	return r.Conn(ctx).
		Where("client_api_id = ? AND permission_id = ?", clientAPIID, permissionID).
		Unscoped().Delete(&ClientPermission{}).Error
}

func (r *clientPermissionRepository) FindByClientAPIID(ctx context.Context, clientAPIID int64) ([]ClientPermission, error) {
	var permissions []ClientPermission
	err := r.Conn(ctx).Where("client_api_id = ?", clientAPIID).
		Preload("Permission").
		Find(&permissions).Error

	if err != nil {
		return nil, err
	}

	return permissions, nil
}

func (r *clientPermissionRepository) FindGrantedPermissionNames(ctx context.Context, clientID int64, audience string) ([]string, error) {
	q := r.Conn(ctx).Model(&ClientPermission{}).
		Select("DISTINCT p.name").
		Joins("JOIN permissions p ON client_permissions.permission_id = p.permission_id").
		Joins("JOIN client_apis ca ON client_permissions.client_api_id = ca.client_api_id").
		// The permission-status filters are REQUIRED: client_permissions has no
		// soft-delete of its own, and the joined permissions get no GORM scope.
		// Without them a deleted or deactivated permission kept being written
		// into every machine token: deleting or deactivating it revoked nothing.
		Where("ca.client_id = ? AND p.deleted_at IS NULL AND p.status = ?", clientID, shared.StatusActive)
	if audience != "" {
		q = q.Joins("JOIN apis a ON ca.api_id = a.api_id").
			Where("a.identifier = ? AND a.deleted_at IS NULL AND a.status = ?", audience, shared.StatusActive)
	}
	var names []string
	if err := q.Scan(&names).Error; err != nil {
		return nil, err
	}
	return names, nil
}

func (r *clientPermissionRepository) FindUserPermissionNamesForAudience(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error) {
	var rows []struct {
		Name string
	}
	// A client granted part of the API passes on only that part; a client with
	// no client_permissions on it is not limited.
	const clientGrants = "SELECT 1 FROM client_permissions cp JOIN client_apis ca ON ca.client_api_id = cp.client_api_id WHERE ca.client_id = ? AND ca.api_id = apis.api_id"
	err := r.Conn(ctx).
		Model(&Permission{}).
		Select("DISTINCT permissions.name").
		Joins("JOIN apis ON apis.api_id = permissions.api_id").
		Joins("JOIN role_permissions ON role_permissions.permission_id = permissions.permission_id").
		Joins("JOIN roles ON roles.role_id = role_permissions.role_id").
		Joins("JOIN user_roles ON user_roles.role_id = roles.role_id").
		Where("user_roles.user_id = ?", userID).
		Scopes(database.TenantScopeOn("permissions", tenantID), database.TenantScopeOn("roles", tenantID), database.TenantScopeOn("apis", tenantID)).
		Where("apis.identifier = ?", apiAudience).
		// The API's "add permissions to the access token" switch (OAU-027).
		Where("apis.include_permissions_in_token").
		Where("permissions.deleted_at IS NULL AND apis.deleted_at IS NULL AND roles.deleted_at IS NULL").
		Where("permissions.status = ? AND roles.status = ? AND apis.status = ?", shared.StatusActive, shared.StatusActive, shared.StatusActive).
		Where("(NOT EXISTS ("+clientGrants+") OR EXISTS ("+clientGrants+" AND cp.permission_id = permissions.permission_id))", clientID, clientID).
		Order("permissions.name ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Name
	}
	return names, nil
}
