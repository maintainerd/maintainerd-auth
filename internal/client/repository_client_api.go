package client

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type ClientAPIRepository interface {
	BaseRepositoryMethods[ClientAPI]
	WithTx(tx *gorm.DB) ClientAPIRepository
	FindByClientAndAPI(ctx context.Context, clientID int64, apiID int64) (*ClientAPI, error)
	FindByClientUUID(ctx context.Context, clientUUID uuid.UUID) ([]ClientAPI, error)
	FindByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) (*ClientAPI, error)
	RemoveByClientAndAPI(ctx context.Context, clientID int64, apiID int64) error
	RemoveByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) error
}

type clientAPIRepository struct {
	*BaseRepository[ClientAPI]
}

func NewClientAPIRepository(db *gorm.DB) ClientAPIRepository {
	return &clientAPIRepository{
		BaseRepository: database.NewBaseRepository[ClientAPI](db, "client_api_uuid", "client_api_id"),
	}
}

func (r *clientAPIRepository) WithTx(tx *gorm.DB) ClientAPIRepository {
	return &clientAPIRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *clientAPIRepository) FindByClientAndAPI(ctx context.Context, clientID int64, apiID int64) (*ClientAPI, error) {
	var clientAPI ClientAPI
	err := r.DB().WithContext(ctx).Where("client_id = ? AND api_id = ?", clientID, apiID).First(&clientAPI).Error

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
	err := r.DB().WithContext(ctx).Joins("JOIN clients ON clients.client_id = client_apis.client_id").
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
	err := r.DB().WithContext(ctx).Joins("JOIN clients ON clients.client_id = client_apis.client_id").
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

func (r *clientAPIRepository) RemoveByClientAndAPI(ctx context.Context, clientID int64, apiID int64) error {
	return r.DB().WithContext(ctx).
		Where("client_id = ? AND api_id = ?", clientID, apiID).
		Unscoped().Delete(&ClientAPI{}).Error
}

func (r *clientAPIRepository) RemoveByClientUUIDAndAPIUUID(ctx context.Context, clientUUID uuid.UUID, apiUUID uuid.UUID) error {
	// First, find the client_api record to get the IDs
	var clientAPI ClientAPI
	err := r.DB().WithContext(ctx).Joins("JOIN clients ON clients.client_id = client_apis.client_id").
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
	return r.DB().WithContext(ctx).Unscoped().Delete(&clientAPI).Error
}
