package notifier

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// SMSConfigRepository defines persistence operations for the sms_config
// entity.
type SMSConfigRepository interface {
	BaseRepositoryMethods[SMSConfig]
	FindByTenantID(ctx context.Context, tenantID int64) (*SMSConfig, error)
}

type smsConfigRepository struct {
	*BaseRepository[SMSConfig]
}

// NewSMSConfigRepository creates a new SMSConfigRepository backed by the
// given database connection.
func NewSMSConfigRepository(db *gorm.DB) SMSConfigRepository {
	return &smsConfigRepository{
		BaseRepository: database.NewBaseRepository[SMSConfig](db, "sms_config_uuid", "sms_config_id"),
	}
}

// FindByTenantID retrieves the single sms_config record for a tenant. Returns
// nil, nil when no record exists.
func (r *smsConfigRepository) FindByTenantID(ctx context.Context, tenantID int64) (*SMSConfig, error) {
	var config SMSConfig
	err := r.Conn(ctx).Scopes(database.TenantScope(tenantID)).First(&config).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &config, nil
}
