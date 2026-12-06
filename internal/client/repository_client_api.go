package client

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type ClientAPIRepository interface {
	BaseRepositoryMethods[ClientAPI]
	FindByClientAndAPI(ctx context.Context, clientID int64, apiID int64) (*ClientAPI, error)
	FindByClientUUID(ctx context.Context, clientUUID uuid.UUID) ([]ClientAPI, error)
	FindByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) (*ClientAPI, error)
	RemoveByClientAndAPI(ctx context.Context, clientID int64, apiID int64) error
	RemoveByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) error
	// CountAudience counts clientID's links to an active API of tenantID whose
	// identifier is identifier: the audience rule every minted token obeys.
	CountAudience(ctx context.Context, tenantID, clientID int64, identifier string) (int64, error)
	// FindAPIByIdentifier returns tenantID's API named by identifier, or nil.
	FindAPIByIdentifier(ctx context.Context, tenantID int64, identifier string) (*API, error)
	// CountServiceAPIs counts tenantID's APIs of serviceID named by any of identifiers.
	CountServiceAPIs(ctx context.Context, tenantID, serviceID int64, identifiers []string) (int64, error)
}

type clientAPIRepository struct {
	*BaseRepository[ClientAPI]
}

func NewClientAPIRepository(db *gorm.DB) ClientAPIRepository {
	return &clientAPIRepository{
		BaseRepository: database.NewBaseRepository[ClientAPI](db, "client_api_uuid", "client_api_id"),
	}
}

func (r *clientAPIRepository) FindByClientAndAPI(ctx context.Context, clientID int64, apiID int64) (*ClientAPI, error) {
	var clientAPI ClientAPI
	err := r.Conn(ctx).Where("client_id = ? AND api_id = ?", clientID, apiID).First(&clientAPI).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &clientAPI, err
}

func (r *clientAPIRepository) FindByClientUUID(ctx context.Context, clientUUID uuid.UUID) ([]ClientAPI, error) {
	var clientAPIs []ClientAPI
	err := r.Conn(ctx).Joins("JOIN clients ON clients.client_id = client_apis.client_id").
		Where("clients.client_uuid = ?", clientUUID).
		Preload("API").
		Preload("Permissions.Permission").
		Find(&clientAPIs).Error

	if err != nil {
		return nil, err
	}

	return clientAPIs, nil
}

func (r *clientAPIRepository) FindByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) (*ClientAPI, error) {
	var clientAPI ClientAPI
	err := r.Conn(ctx).Joins("JOIN clients ON clients.client_id = client_apis.client_id").
		Joins("JOIN apis ON apis.api_id = client_apis.api_id").
		Where("clients.client_uuid = ? AND apis.api_uuid = ?", clientUUID, apiUUID).
		Preload("API").
		Preload("Permissions.Permission").
		First(&clientAPI).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &clientAPI, nil
}

func (r *clientAPIRepository) CountAudience(ctx context.Context, tenantID, clientID int64, identifier string) (int64, error) {
	var count int64
	err := r.Conn(ctx).
		Model(&API{}).
		Joins("JOIN client_apis ON client_apis.api_id = apis.api_id").
		Scopes(database.TenantScopeOn("apis", tenantID)).
		Where("apis.identifier = ?", identifier).
		Where("apis.status = ?", shared.StatusActive).
		Where("apis.deleted_at IS NULL").
		Where("client_apis.client_id = ?", clientID).
		Count(&count).Error
	return count, err
}

func (r *clientAPIRepository) FindAPIByIdentifier(ctx context.Context, tenantID int64, identifier string) (*API, error) {
	var api API
	err := r.Conn(ctx).Scopes(database.TenantScope(tenantID)).Where("identifier = ?", identifier).
		Limit(1).Find(&api).Error
	if err != nil {
		return nil, err
	}
	if api.APIID == 0 {
		return nil, nil
	}
	return &api, nil
}

func (r *clientAPIRepository) CountServiceAPIs(ctx context.Context, tenantID, serviceID int64, identifiers []string) (int64, error) {
	var count int64
	err := r.Conn(ctx).Model(&API{}).Scopes(database.TenantScope(tenantID)).
		Where("service_id = ? AND identifier IN ?", serviceID, identifiers).
		Count(&count).Error
	return count, err
}

func (r *clientAPIRepository) RemoveByClientAndAPI(ctx context.Context, clientID int64, apiID int64) error {
	return r.Conn(ctx).
		Where("client_id = ? AND api_id = ?", clientID, apiID).
		Unscoped().Delete(&ClientAPI{}).Error
}

func (r *clientAPIRepository) RemoveByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) error {
	// First, find the client_api record to get the IDs
	var clientAPI ClientAPI
	err := r.Conn(ctx).Joins("JOIN clients ON clients.client_id = client_apis.client_id").
		Joins("JOIN apis ON apis.api_id = client_apis.api_id").
		Where("clients.client_uuid = ? AND apis.api_uuid = ?", clientUUID, apiUUID).
		First(&clientAPI).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil // Already deleted or doesn't exist
		}
		return err
	}

	// Now delete using the primary key
	return r.Conn(ctx).Unscoped().Delete(&clientAPI).Error
}
