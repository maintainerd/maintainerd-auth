package branding

import (
	"context"
	"errors"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type SMSTemplateRepositoryGetFilter struct {
	TenantID  *int64
	Name      *string
	Status    []string
	IsDefault *bool
	IsSystem  *bool
	Encoding  *string
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type SMSTemplateRepository interface {
	BaseRepositoryMethods[SMSTemplate]
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*SMSTemplate, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) (*SMSTemplate, error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*SMSTemplate, error)
	FindPaginated(ctx context.Context, filter SMSTemplateRepositoryGetFilter) (*PaginationResult[SMSTemplate], error)
}

type smsTemplateRepository struct {
	*BaseRepository[SMSTemplate]
}

func NewSMSTemplateRepository(db *gorm.DB) SMSTemplateRepository {
	return &smsTemplateRepository{
		BaseRepository: database.NewBaseRepository[SMSTemplate](db, "sms_template_uuid", "sms_template_id"),
	}
}

// FindByUUIDAndTenantID retrieves an SMS template by UUID and tenant ID
func (r *smsTemplateRepository) FindByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) (*SMSTemplate, error) {
	var template SMSTemplate
	err := r.Conn(ctx).
		Where("sms_template_uuid = ?", uuid).Scopes(database.TenantScope(tenantID)).
		First(&template).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &template, nil
}

// FindPaginated retrieves paginated SMS templates with filtering
func (r *smsTemplateRepository) FindPaginated(ctx context.Context, filter SMSTemplateRepositoryGetFilter) (*PaginationResult[SMSTemplate], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&SMSTemplate{})

	// Apply filters
	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	query = database.ApplyILike(query, "name", filter.Name)
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.IsDefault != nil {
		query = query.Where("is_default = ?", *filter.IsDefault)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}

	// Apply sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[SMSTemplate](query, filter.Page, filter.Limit)
}

// FindByNameAndTenantID retrieves the tenant's active SMS template by name.
// Returns nil, nil when there is none.
func (r *smsTemplateRepository) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*SMSTemplate, error) {
	var template SMSTemplate
	err := r.Conn(ctx).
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
