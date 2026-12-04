package tenant

import (
	"context"
	"errors"
	"fmt"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// TenantSettingRepository defines persistence operations for the
// tenant_settings entity.
type TenantSettingRepository interface {
	BaseRepositoryMethods[TenantSetting]
	WithTx(tx *gorm.DB) TenantSettingRepository
	FindByTenantID(ctx context.Context, tenantID int64) (*TenantSetting, error)
	// MergeConfig shallow-merges patch (a JSON object) into one config column
	// in a single UPDATE and returns the updated row, or nil when the tenant
	// has no settings row. column must be a tenant_settings config column.
	MergeConfig(ctx context.Context, tenantID int64, column string, patch []byte) (*TenantSetting, error)
}

type tenantSettingRepository struct {
	*BaseRepository[TenantSetting]
}

// NewTenantSettingRepository creates a new TenantSettingRepository backed by
// the given database connection.
func NewTenantSettingRepository(db *gorm.DB) TenantSettingRepository {
	return &tenantSettingRepository{
		BaseRepository: database.NewBaseRepository[TenantSetting](db, "tenant_setting_uuid", "tenant_setting_id"),
	}
}

// WithTx returns a copy of the repository bound to the supplied transaction.
func (r *tenantSettingRepository) WithTx(tx *gorm.DB) TenantSettingRepository {
	return &tenantSettingRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

// FindByTenantID retrieves the single tenant_settings record for a tenant.
// Returns nil, nil when no record exists.
func (r *tenantSettingRepository) FindByTenantID(ctx context.Context, tenantID int64) (*TenantSetting, error) {
	var setting TenantSetting
	err := r.DB().WithContext(ctx).Scopes(database.TenantScope(tenantID)).First(&setting).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &setting, nil
}

// MergeConfig runs the merge in SQL (jsonb ||) rather than read-modify-save, so
// two concurrent section saves cannot revert each other (DAT-013).
func (r *tenantSettingRepository) MergeConfig(ctx context.Context, tenantID int64, column string, patch []byte) (*TenantSetting, error) {
	switch column {
	case "rate_limit_config", "audit_config", "maintenance_config":
	default:
		return nil, fmt.Errorf("tenant_settings: not a config column: %q", column)
	}
	var rows []TenantSetting
	err := r.DB().WithContext(ctx).Raw(`UPDATE tenant_settings SET `+column+` = `+column+` || ?::jsonb, updated_at = now()
		WHERE tenant_id = ? RETURNING *`, string(patch), tenantID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}
