package webhook

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WebhookEndpointRepositoryGetFilter holds query parameters for paginated
// webhook endpoint lookups.
type WebhookEndpointRepositoryGetFilter struct {
	URL       *string
	TenantID  *int64
	Status    []string
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

// WebhookEndpointRepository defines persistence operations for the
// webhook_endpoints entity.
type WebhookEndpointRepository interface {
	BaseRepositoryMethods[WebhookEndpoint]
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*WebhookEndpoint, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByID(ctx context.Context, id any, preloads ...string) (*WebhookEndpoint, error)
	FindByTenantID(ctx context.Context, tenantID int64) ([]WebhookEndpoint, error)
	FindActiveByTenantID(ctx context.Context, tenantID int64) ([]WebhookEndpoint, error)
	FindByUUIDAndTenantID(ctx context.Context, webhookEndpointUUID uuid.UUID, tenantID int64) (*WebhookEndpoint, error)
	FindPaginated(ctx context.Context, filter WebhookEndpointRepositoryGetFilter) (*PaginationResult[WebhookEndpoint], error)
	UpdateLastTriggeredAt(ctx context.Context, webhookEndpointID int64, t time.Time) error
	// CountByTenantID returns the number of (non-deleted) endpoints for a tenant.
	CountByTenantID(ctx context.Context, tenantID int64) (int64, error)
	// IncrementConsecutiveFailures atomically bumps the failure counter and returns the new value.
	IncrementConsecutiveFailures(ctx context.Context, webhookEndpointID int64) (int, error)
	// ResetConsecutiveFailures zeroes the failure counter after a successful delivery.
	ResetConsecutiveFailures(ctx context.Context, webhookEndpointID int64) error
	// Quarantine marks an endpoint inactive after sustained failures.
	Quarantine(ctx context.Context, webhookEndpointID int64) error
}

type webhookEndpointRepository struct {
	*BaseRepository[WebhookEndpoint]
}

// NewWebhookEndpointRepository creates a new WebhookEndpointRepository backed
// by the given database connection.
func NewWebhookEndpointRepository(db *gorm.DB) WebhookEndpointRepository {
	return &webhookEndpointRepository{
		BaseRepository: database.NewBaseRepository[WebhookEndpoint](db, "webhook_endpoint_uuid", "webhook_endpoint_id"),
	}
}

// webhookEndpointEditableColumns are the columns an endpoint edit writes. GORM's
// struct Updates skips zero values, so without Select an edit could never store
// max_retries 0, subscribe_all false or an emptied description.
// columnStatus is the status column of webhook_endpoints.
const columnStatus = "status"

var webhookEndpointEditableColumns = []string{
	"url", "secret_encrypted", "subscribe_all", "max_retries", "timeout_seconds", "description", columnStatus,
}

// UpdateByUUID writes an edited endpoint, zero values included, and returns the
// stored row. The write is scoped to the endpoint's own tenant, so it cannot
// reach another tenant's row whatever uuid it is handed (MTN-005). The payload
// is the endpoint the service loaded and edited; anything else is refused.
func (r *webhookEndpointRepository) UpdateByUUID(ctx context.Context, id any, updatedData any) (*WebhookEndpoint, error) {
	ep, ok := updatedData.(*WebhookEndpoint)
	if !ok || ep.TenantID == 0 {
		return nil, errors.New("webhook endpoint update needs the tenant's endpoint")
	}
	var result *WebhookEndpoint
	err := r.Conn(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&WebhookEndpoint{}).Where("webhook_endpoint_uuid = ?", id).Scopes(database.TenantScope(ep.TenantID)).
			Select(webhookEndpointEditableColumns).Updates(ep).Error; err != nil {
			return err
		}
		var stored WebhookEndpoint
		if err := tx.Where("webhook_endpoint_uuid = ?", id).Scopes(database.TenantScope(ep.TenantID)).First(&stored).Error; err != nil {
			return err
		}
		result = &stored
		return nil
	})
	return result, err
}

// FindByTenantID retrieves all webhook endpoints belonging to a tenant.
func (r *webhookEndpointRepository) FindByTenantID(ctx context.Context, tenantID int64) ([]WebhookEndpoint, error) {
	var endpoints []WebhookEndpoint
	err := r.Conn(ctx).Scopes(database.TenantScope(tenantID)).Find(&endpoints).Error
	if err != nil {
		return nil, err
	}
	return endpoints, nil
}

// FindByUUIDAndTenantID retrieves a single webhook endpoint by UUID scoped to
// a tenant. Returns nil, nil when no record exists.
func (r *webhookEndpointRepository) FindByUUIDAndTenantID(ctx context.Context, webhookEndpointUUID uuid.UUID, tenantID int64) (*WebhookEndpoint, error) {
	var endpoint WebhookEndpoint
	err := r.Conn(ctx).Where("webhook_endpoint_uuid = ?", webhookEndpointUUID).Scopes(database.TenantScope(tenantID)).First(&endpoint).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &endpoint, nil
}

// FindPaginated retrieves paginated webhook endpoints with filtering.
func (r *webhookEndpointRepository) FindPaginated(ctx context.Context, filter WebhookEndpointRepositoryGetFilter) (*PaginationResult[WebhookEndpoint], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&WebhookEndpoint{})

	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.URL != nil && *filter.URL != "" {
		query = query.Where("url ILIKE ?", "%"+database.EscapeLike(*filter.URL)+"%")
	}

	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[WebhookEndpoint](query, filter.Page, filter.Limit)
}

// FindActiveByTenantID retrieves all active (non-deleted) webhook endpoints for a tenant.
func (r *webhookEndpointRepository) FindActiveByTenantID(ctx context.Context, tenantID int64) ([]WebhookEndpoint, error) {
	var endpoints []WebhookEndpoint
	err := r.Conn(ctx).Where("status = ?", shared.StatusActive).Scopes(database.TenantScope(tenantID)).Find(&endpoints).Error
	if err != nil {
		return nil, err
	}
	return endpoints, nil
}

// UpdateLastTriggeredAt sets last_triggered_at for a webhook endpoint.
func (r *webhookEndpointRepository) UpdateLastTriggeredAt(ctx context.Context, webhookEndpointID int64, t time.Time) error {
	return r.Conn(ctx).Model(&WebhookEndpoint{}).
		Where("webhook_endpoint_id = ?", webhookEndpointID).
		Update("last_triggered_at", t).Error
}

// CountByTenantID returns the number of non-deleted endpoints for a tenant.
func (r *webhookEndpointRepository) CountByTenantID(ctx context.Context, tenantID int64) (int64, error) {
	var count int64
	err := r.Conn(ctx).Model(&WebhookEndpoint{}).Scopes(database.TenantScope(tenantID)).Count(&count).Error
	return count, err
}

// IncrementConsecutiveFailures atomically increments the failure counter and
// returns the new value, so callers can decide whether to quarantine.
func (r *webhookEndpointRepository) IncrementConsecutiveFailures(ctx context.Context, webhookEndpointID int64) (int, error) {
	var ep WebhookEndpoint
	err := r.Conn(ctx).Model(&WebhookEndpoint{}).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "consecutive_failures"}}}).
		Where("webhook_endpoint_id = ?", webhookEndpointID).
		UpdateColumn("consecutive_failures", gorm.Expr("consecutive_failures + 1")).
		Scan(&ep).Error
	if err != nil {
		return 0, err
	}
	return ep.ConsecutiveFailures, nil
}

// ResetConsecutiveFailures zeroes the failure counter (called after a success).
func (r *webhookEndpointRepository) ResetConsecutiveFailures(ctx context.Context, webhookEndpointID int64) error {
	return r.Conn(ctx).Model(&WebhookEndpoint{}).
		Where("webhook_endpoint_id = ? AND consecutive_failures > 0", webhookEndpointID).
		UpdateColumn("consecutive_failures", 0).Error
}

// Quarantine marks an endpoint inactive (quarantined) after sustained failures.
func (r *webhookEndpointRepository) Quarantine(ctx context.Context, webhookEndpointID int64) error {
	return r.Conn(ctx).Model(&WebhookEndpoint{}).
		Where("webhook_endpoint_id = ?", webhookEndpointID).
		Update("status", "quarantined").Error
}
