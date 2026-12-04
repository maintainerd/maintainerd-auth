package client

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type ClientURIRepository interface {
	BaseRepositoryMethods[ClientURI]
	WithTx(tx *gorm.DB) ClientURIRepository
	FindByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) (*ClientURI, error)
	FindByURIAndType(ctx context.Context, uri string, uriType string, clientID int64, tenantID int64) (*ClientURI, error)
	FindByClientIDAndType(ctx context.Context, clientID int64, uriType string, tenantID int64) ([]ClientURI, error)
	DeleteByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) error
}

type clientURIRepository struct {
	*BaseRepository[ClientURI]
}

func NewClientURIRepository(db *gorm.DB) ClientURIRepository {
	return &clientURIRepository{
		BaseRepository: database.NewBaseRepository[ClientURI](db, "client_uri_uuid", "client_uri_id"),
	}
}

func (r *clientURIRepository) WithTx(tx *gorm.DB) ClientURIRepository {
	return &clientURIRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *clientURIRepository) FindByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) (*ClientURI, error) {
	var clientURI ClientURI
	err := r.DB().WithContext(ctx).Where("client_uri_uuid = ?", uuid).Scopes(database.TenantScope(tenantID)).First(&clientURI).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &clientURI, nil
}

func (r *clientURIRepository) FindByURIAndType(ctx context.Context, uri string, uriType string, clientID int64, tenantID int64) (*ClientURI, error) {
	var clientURI ClientURI
	err := r.DB().WithContext(ctx).Where("uri = ? AND type = ? AND client_id = ?", uri, uriType, clientID).Scopes(database.TenantScope(tenantID)).First(&clientURI).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &clientURI, nil
}

func (r *clientURIRepository) FindByClientIDAndType(ctx context.Context, clientID int64, uriType string, tenantID int64) ([]ClientURI, error) {
	var clientURIs []ClientURI
	err := r.DB().WithContext(ctx).Where("client_id = ? AND type = ?", clientID, uriType).Scopes(database.TenantScope(tenantID)).Find(&clientURIs).Error

	if err != nil {
		return nil, err
	}

	return clientURIs, nil
}

func (r *clientURIRepository) DeleteByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) error {
	result := r.DB().WithContext(ctx).Where("client_uri_uuid = ?", uuid).Scopes(database.TenantScope(tenantID)).Delete(&ClientURI{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
