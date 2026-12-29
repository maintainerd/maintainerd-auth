package branding

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// BrandImageRepository stores uploaded pictures.
type BrandImageRepository interface {
	Create(ctx context.Context, image *BrandImage) error
	FindByUUID(ctx context.Context, id uuid.UUID) (*BrandImage, error)
	// DeleteUnused removes the tenant's pictures uploaded before the given time
	// that no theme and no application uses.
	DeleteUnused(ctx context.Context, tenantID int64, before time.Time) error
}

type brandImageRepository struct{ db *gorm.DB }

// NewBrandImageRepository creates a BrandImageRepository on db.
func NewBrandImageRepository(db *gorm.DB) BrandImageRepository {
	return &brandImageRepository{db: db}
}

func (r *brandImageRepository) Create(ctx context.Context, image *BrandImage) error {
	return database.Conn(ctx, r.db).Create(image).Error
}

func (r *brandImageRepository) FindByUUID(ctx context.Context, id uuid.UUID) (*BrandImage, error) {
	var image BrandImage
	err := database.Conn(ctx, r.db).Where("brand_image_uuid = ?", id).First(&image).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &image, nil
}

func (r *brandImageRepository) DeleteUnused(ctx context.Context, tenantID int64, before time.Time) error {
	return database.Conn(ctx, r.db).Exec(`
DELETE FROM brand_images i
WHERE i.tenant_id = ? AND i.created_at < ?
  AND NOT EXISTS (
    SELECT 1 FROM branding b
    WHERE b.tenant_id = i.tenant_id
      AND (strpos(b.logo_url, i.brand_image_uuid::text) > 0
        OR strpos(b.favicon_url, i.brand_image_uuid::text) > 0
        OR strpos(b.metadata::text, i.brand_image_uuid::text) > 0))
  AND NOT EXISTS (
    SELECT 1 FROM clients c
    WHERE c.tenant_id = i.tenant_id AND strpos(c.logo_uri, i.brand_image_uuid::text) > 0)`,
		tenantID, before).Error
}
