package branding

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// BrandingRepository defines persistence operations for the branding entity.
type BrandingRepository interface {
	BaseRepositoryMethods[Branding]
	FindByID(ctx context.Context, id any, preloads ...string) (*Branding, error)
	// FindPublicByID returns branding WITHOUT the logo bytes.
	//
	// The theming payload a login page fetches carries logo_url, and the browser
	// then requests the image from the logo endpoint (which is Redis-cached). The
	// bytes are therefore never used by this read — but the ORM's default
	// SELECT * fetched them anyway, so every login page render pulled up to
	// 256 KB out of Postgres and discarded it. Naming the columns is what keeps
	// that off the hottest unauthenticated path.
	FindPublicByID(ctx context.Context, id int64) (*Branding, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Branding, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	// UpdateByID writes only the given columns (DAT-013).
	UpdateByID(ctx context.Context, id any, updatedData any) (*Branding, error)
	FindByTenantID(ctx context.Context, tenantID int64) (*Branding, error)
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]Branding, error)
	FindActive(ctx context.Context, tenantID int64) (*Branding, error)
	FindSystem(ctx context.Context, tenantID int64) (*Branding, error)
	FindSystemDefault(ctx context.Context) (*Branding, error)
	DeactivateAll(ctx context.Context, tenantID int64) error
	// FindIDByUUID returns the id of the tenant's live theme brandingUUID, 0
	// when the tenant has none.
	FindIDByUUID(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (int64, error)
}

type brandingRepository struct {
	*BaseRepository[Branding]
}

// NewBrandingRepository creates a new BrandingRepository backed by the given
// database connection.
func NewBrandingRepository(db *gorm.DB) BrandingRepository {
	return &brandingRepository{
		BaseRepository: database.NewBaseRepository[Branding](db, "branding_uuid", "branding_id"),
	}
}

// FindByTenantID retrieves the FIRST branding record for a tenant. Returns
// nil, nil when no record exists.
// brandingPublicColumns is every column except logo_data — the theming read
// needs all of them and none of the bytes.
var brandingPublicColumns = []string{
	"branding_id", "branding_uuid", "tenant_id", "name", "logo_url",
	"logo_content_type", "favicon_url", "settings", "is_active", "is_system",
	"created_at", "updated_at",
}

func (r *brandingRepository) FindPublicByID(ctx context.Context, id int64) (*Branding, error) {
	var b Branding
	err := r.Conn(ctx).Select(brandingPublicColumns).Where("branding_id = ?", id).First(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *brandingRepository) FindByTenantID(ctx context.Context, tenantID int64) (*Branding, error) {
	var branding Branding
	err := r.Conn(ctx).Scopes(database.TenantScope(tenantID)).First(&branding).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &branding, nil
}

// FindAllByTenantID returns every branding record for a tenant, system records
// first, then newest. Used by the admin branding list.
func (r *brandingRepository) FindAllByTenantID(ctx context.Context, tenantID int64) ([]Branding, error) {
	var brandings []Branding
	err := r.Conn(ctx).
		Where("deleted_at IS NULL").Scopes(database.TenantScope(tenantID)).
		Order("is_system DESC, created_at ASC").
		Find(&brandings).Error
	return brandings, err
}

// FindActive returns the active branding for a tenant, or falls back to the
// system branding if no custom active record exists. When tenantID is 0,
// resolves the global system branding (active, is_system=true) directly.
func (r *brandingRepository) FindActive(ctx context.Context, tenantID int64) (*Branding, error) {
	if tenantID == 0 {
		return r.FindSystemDefault(ctx)
	}
	var b Branding
	err := r.Conn(ctx).
		Where("is_active = ? AND deleted_at IS NULL", true).Scopes(database.TenantScope(tenantID)).
		First(&b).Error
	if err == nil {
		return &b, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return r.FindSystem(ctx, tenantID)
}

func (r *brandingRepository) FindSystemDefault(ctx context.Context) (*Branding, error) {
	var b Branding
	err := r.Conn(ctx).
		Where("is_system = true AND is_active = true AND deleted_at IS NULL").
		First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

// FindSystem returns the immutable system branding record.
func (r *brandingRepository) FindSystem(ctx context.Context, tenantID int64) (*Branding, error) {
	var b Branding
	err := r.Conn(ctx).
		Where("is_system = ? AND deleted_at IS NULL", true).Scopes(database.TenantScope(tenantID)).
		First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

// DeactivateAll sets is_active=false for ALL branding records of the given
// tenant (including system records) so a different one can become active —
// system themes (e.g. light/dark) are switchable, just not deletable.
func (r *brandingRepository) DeactivateAll(ctx context.Context, tenantID int64) error {
	return r.Conn(ctx).
		Model(&Branding{}).
		Scopes(database.TenantScope(tenantID)).
		Update("is_active", false).Error
}

func (r *brandingRepository) FindIDByUUID(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (int64, error) {
	var b Branding
	err := r.Conn(ctx).Select("branding_id").Where("branding_uuid = ?", brandingUUID).
		Scopes(database.TenantScope(tenantID)).First(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return b.BrandingID, err
}
