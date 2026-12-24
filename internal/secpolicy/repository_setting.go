package secpolicy

import (
	"context"
	"errors"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type SecuritySettingRepositoryGetFilter struct {
	TenantID  *int64
	Version   *int
	CreatedBy *int64
	UpdatedBy *int64
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type SecuritySettingRepository interface {
	BaseRepositoryMethods[SecuritySetting]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*SecuritySetting, error)
	// FindByTenantID returns the tenant's security setting, or nil when not found.
	FindByTenantID(ctx context.Context, tenantID int64) (*SecuritySetting, error)
	FindPaginated(ctx context.Context, filter SecuritySettingRepositoryGetFilter) (*PaginationResult[SecuritySetting], error)
	IncrementVersion(ctx context.Context, securitySettingID int64) error
	// LockByTenantID row-locks the tenant's setting (FOR UPDATE) for the rest of
	// the caller's transaction; a no-op when the row does not exist yet.
	LockByTenantID(ctx context.Context, tenantID int64) error
}

type securitySettingRepository struct {
	*BaseRepository[SecuritySetting]
}

func NewSecuritySettingRepository(db *gorm.DB) SecuritySettingRepository {
	return &securitySettingRepository{
		BaseRepository: database.NewBaseRepository[SecuritySetting](db, "security_setting_uuid", "security_setting_id"),
	}
}

// FindByTenantID reads the tenant's row, once per ctx under WithSettingsReadMemo.
// A failed read is not memoized.
func (r *securitySettingRepository) FindByTenantID(ctx context.Context, tenantID int64) (*SecuritySetting, error) {
	if ss, ok := memoizedSettings(ctx, tenantID); ok {
		return ss, nil
	}
	var securitySetting SecuritySetting
	err := r.Conn(ctx).Scopes(database.TenantScope(tenantID)).First(&securitySetting).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rememberSettings(ctx, tenantID, nil)
			return nil, nil
		}
		return nil, err
	}
	rememberSettings(ctx, tenantID, &securitySetting)
	return &securitySetting, nil
}

func (r *securitySettingRepository) FindPaginated(ctx context.Context, filter SecuritySettingRepositoryGetFilter) (*PaginationResult[SecuritySetting], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&SecuritySetting{})

	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	if filter.Version != nil {
		query = query.Where("version = ?", *filter.Version)
	}
	if filter.CreatedBy != nil {
		query = query.Where("created_by = ?", *filter.CreatedBy)
	}
	if filter.UpdatedBy != nil {
		query = query.Where("updated_by = ?", *filter.UpdatedBy)
	}

	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[SecuritySetting](query, filter.Page, filter.Limit)
}

func (r *securitySettingRepository) LockByTenantID(ctx context.Context, tenantID int64) error {
	return r.Conn(ctx).Exec("SELECT 1 FROM security_settings WHERE tenant_id = ? FOR UPDATE", tenantID).Error
}

func (r *securitySettingRepository) IncrementVersion(ctx context.Context, securitySettingID int64) error {
	return r.Conn(ctx).Model(&SecuritySetting{}).
		Where("security_setting_id = ?", securitySettingID).
		UpdateColumn("version", gorm.Expr("version + ?", 1)).Error
}
