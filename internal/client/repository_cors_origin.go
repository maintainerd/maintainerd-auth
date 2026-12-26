package client

import (
	"context"

	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// CORSOriginRepository reads the origins client registrations allow.
type CORSOriginRepository interface {
	// RegisteredCORSOrigins lists the origin and redirect URIs of every active
	// client of an active tenant, deployment-wide (see CORSOriginResolver).
	RegisteredCORSOrigins(ctx context.Context) ([]string, error)
}

type corsOriginRepository struct{ db *gorm.DB }

// NewCORSOriginRepository builds the repository over db.
func NewCORSOriginRepository(db *gorm.DB) CORSOriginRepository {
	return &corsOriginRepository{db: db}
}

func (r *corsOriginRepository) RegisteredCORSOrigins(ctx context.Context) ([]string, error) {
	var uris []string
	err := r.db.WithContext(ctx).
		Model(&ClientURI{}).
		Select("client_uris.uri AS uri").
		Joins("JOIN clients ON clients.client_id = client_uris.client_id").
		Joins("JOIN tenants ON tenants.tenant_id = clients.tenant_id").
		Where("(client_uris.type IN ? OR (client_uris.type = ? AND clients.client_type <> ?))",
			[]string{shared.ClientURITypeCORSOrigin, shared.ClientURITypeOrigin},
			shared.ClientURITypeRedirect, shared.ClientTypeM2M).
		Where("client_uris.deleted_at IS NULL").
		// The clients side is joined with a raw string, so GORM's soft-delete scope
		// covers client_uris only. Without this predicate a soft-deleted client's
		// origin stays in the allow-list; that it currently does not is incidental
		// (DeleteByUUID soft-deletes the ClientURI rows first), not a guarantee.
		Where("clients.deleted_at IS NULL").
		Where("clients.status = ?", shared.StatusActive).
		// A suspended or deleted tenant must not keep a live cross-origin grant on a
		// surface that still resolves.
		Where("tenants.deleted_at IS NULL").
		Where("tenants.status = ?", shared.StatusActive).
		Scan(&uris).Error
	return uris, err
}
