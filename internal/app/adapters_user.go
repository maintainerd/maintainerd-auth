package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

type userRoleRepo struct {
	*database.BaseRepository[user.Role]
}

func newUserRoleRepo(db *gorm.DB) user.RoleRepository {
	return &userRoleRepo{database.NewBaseRepository[user.Role](db, "role_uuid", "role_id")}
}

func (r *userRoleRepo) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*user.Role, error) {
	var role user.Role
	err := r.Conn(ctx).Where("name = ? AND tenant_id = ?", name, tenantID).First(&role).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &role, nil
}

func (r *userRoleRepo) FindPaginated(ctx context.Context, filter user.RoleRepositoryGetFilter) (*user.PaginationResult[user.Role], error) {
	conditions := map[string]any{"tenant_id": filter.TenantID}
	if filter.Name != nil {
		conditions["name"] = *filter.Name
	}
	if filter.Status != nil {
		conditions["status"] = *filter.Status
	}
	if filter.IsDefault != nil {
		conditions["is_default"] = *filter.IsDefault
	}
	if filter.IsSystem != nil {
		conditions["is_system"] = *filter.IsSystem
	}
	return r.Paginate(ctx, conditions, filter.Page, filter.Limit)
}

type userClientRepo struct {
	*database.BaseRepository[user.Client]
}

func newUserClientRepo(db *gorm.DB) user.ClientRepository {
	return &userClientRepo{database.NewBaseRepository[user.Client](db, "client_uuid", "client_id")}
}

func (r *userClientRepo) FindByUUIDAndTenantID(ctx context.Context, clientUUID uuid.UUID, tenantID int64) (*user.Client, error) {
	var c user.Client
	err := r.Conn(ctx).Where("client_uuid = ? AND tenant_id = ?", clientUUID, tenantID).First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func (r *userClientRepo) FindDefaultByTenantID(ctx context.Context, tenantID int64) (*user.Client, error) {
	var c user.Client
	err := r.Conn(ctx).Where("tenant_id = ? AND is_default = ?", tenantID, true).First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func (r *userClientRepo) FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*user.Client, error) {
	query := r.Conn(ctx).Model(&user.Client{}).Preload("Tenant").
		Where("clients.identifier = ?", clientID).
		// Same gates as client.clientRepository.FindByClientIDAndIdentityProvider.
		// This adapter backs the federated login path, so leaving them off meant a
		// disabled connection or a deactivated provider still minted tokens — the
		// later reachability checks only bite on subsequent API calls, by which
		// point a full-TTL access token has already been issued.
		Where("clients.status = ? AND clients.deleted_at IS NULL", shared.StatusActive)
	if identityProviderIdentifier != "" {
		query = query.
			Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
			Joins("JOIN identity_providers ON identity_providers.identity_provider_id = client_identity_providers.identity_provider_id").
			Where("identity_providers.identifier = ?", identityProviderIdentifier).
			Where("identity_providers.status = ? AND identity_providers.deleted_at IS NULL", shared.StatusActive).
			Where("client_identity_providers.enabled = TRUE AND client_identity_providers.deleted_at IS NULL")
	}
	var c user.Client
	err := query.First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func (r *userClientRepo) FindByIdentifier(ctx context.Context, identifier string) (*user.Client, error) {
	var c user.Client
	err := r.Conn(ctx).Where("identifier = ?", identifier).First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *userClientRepo) FindByIDs(ctx context.Context, ids []int64) ([]user.Client, error) {
	var clients []user.Client
	err := r.Conn(ctx).Model(&user.Client{}).Where("client_id IN ?", ids).Find(&clients).Error
	return clients, err
}
