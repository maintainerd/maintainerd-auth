package branding

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type EmailTemplateRepositoryGetFilter struct {
	Name      *string
	Status    []string
	TenantID  *int64
	IsDefault *bool
	IsSystem  *bool
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type EmailTemplateRepository interface {
	BaseRepositoryMethods[EmailTemplate]
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*EmailTemplate, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByUUIDAndTenantID(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64, preloads ...string) (*EmailTemplate, error)
	FindByName(ctx context.Context, name string) (*EmailTemplate, error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*EmailTemplate, error)
	FindPaginated(ctx context.Context, filter EmailTemplateRepositoryGetFilter) (*PaginationResult[EmailTemplate], error)
}

type emailTemplateRepository struct {
	*BaseRepository[EmailTemplate]
}

func NewEmailTemplateRepository(db *gorm.DB) EmailTemplateRepository {
	return &emailTemplateRepository{
		BaseRepository: database.NewBaseRepository[EmailTemplate](db, "email_template_uuid", "email_template_id"),
	}
}

// FindByUUIDAndTenantID retrieves an email template by UUID and tenant ID
func (r *emailTemplateRepository) FindByUUIDAndTenantID(ctx context.Context, emailTemplateUUID uuid.UUID, tenantID int64, preloads ...string) (*EmailTemplate, error) {
	var template EmailTemplate
	query := r.DB().WithContext(ctx).Where("email_template_uuid = ?", emailTemplateUUID).Scopes(database.TenantScope(tenantID))

	for _, preload := range preloads {
		query = query.Preload(preload)
	}

	err := query.First(&template).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

// FindByName retrieves an active email template by its name
// FindByName returns the platform default: the system tenant's active template
// with that name. It used to match any tenant's row, so a tenant without its own
// template was mailed another tenant's content (TEN-011).
func (r *emailTemplateRepository) FindByName(ctx context.Context, name string) (*EmailTemplate, error) {
	var template EmailTemplate
	err := r.DB().WithContext(ctx).
		Where("name = ? AND status = ? AND tenant_id = (SELECT tenant_id FROM tenants WHERE is_system = true AND deleted_at IS NULL LIMIT 1)", name, shared.StatusActive).
		First(&template).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

func (r *emailTemplateRepository) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*EmailTemplate, error) {
	var template EmailTemplate
	err := r.DB().WithContext(ctx).
		Where("name = ? AND status = ?", name, shared.StatusActive).Scopes(database.TenantScope(tenantID)).
		First(&template).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

// FindPaginated retrieves paginated email templates with filtering
func (r *emailTemplateRepository) FindPaginated(ctx context.Context, filter EmailTemplateRepositoryGetFilter) (*PaginationResult[EmailTemplate], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.DB().WithContext(ctx).Model(&EmailTemplate{})

	// Apply filters
	query = database.ApplyILike(query, "name", filter.Name)
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	if filter.IsDefault != nil {
		query = query.Where("is_default = ?", *filter.IsDefault)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}

	// Apply sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[EmailTemplate](query, filter.Page, filter.Limit)
}
