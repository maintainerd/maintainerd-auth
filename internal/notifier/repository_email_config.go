package notifier

import (
	"context"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// EmailConfigRepository defines persistence operations for the email_config
// entity.
type EmailConfigRepository interface {
	BaseRepositoryMethods[EmailConfig]
	FindByTenantID(ctx context.Context, tenantID int64) (*EmailConfig, error)
	FindActiveByTenantID(ctx context.Context, tenantID int64) (*EmailConfig, error)
}

type emailConfigRepository struct {
	*BaseRepository[EmailConfig]
}

// NewEmailConfigRepository creates a new EmailConfigRepository backed by the
// given database connection.
func NewEmailConfigRepository(db *gorm.DB) EmailConfigRepository {
	return &emailConfigRepository{
		BaseRepository: database.NewBaseRepository[EmailConfig](db, "email_config_uuid", "email_config_id"),
	}
}

// FindByTenantID retrieves the single email_config record for a tenant.
// Returns nil, nil when no record exists.
func (r *emailConfigRepository) FindByTenantID(ctx context.Context, tenantID int64) (*EmailConfig, error) {
	return firstOrNil[EmailConfig](r.Conn(ctx).Scopes(database.TenantScope(tenantID)))
}

// FindActiveByTenantID retrieves the tenant's email_config record when it is
// active (status = active, not soft-deleted). Returns nil, nil otherwise: it is
// the row delivery reads.
func (r *emailConfigRepository) FindActiveByTenantID(ctx context.Context, tenantID int64) (*EmailConfig, error) {
	return firstOrNil[EmailConfig](r.Conn(ctx).Scopes(database.TenantScope(tenantID)).Where("status = ?", shared.StatusActive))
}
