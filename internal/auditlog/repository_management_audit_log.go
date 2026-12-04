package auditlog

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// ManagementAuditLogRepository is the persistence layer for management audit log entries.
type ManagementAuditLogRepository interface {
	Create(ctx context.Context, record *ManagementAuditLog) error
	FindPaginated(ctx context.Context, tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error)
	FindByUUIDAndTenantID(ctx context.Context, auditLogUUID uuid.UUID, tenantID int64) (*ManagementAuditLog, error)
}

type managementAuditLogRepository struct {
	*BaseRepository[ManagementAuditLog]
}

func NewManagementAuditLogRepository(db *gorm.DB) ManagementAuditLogRepository {
	return &managementAuditLogRepository{
		BaseRepository: database.NewBaseRepository[ManagementAuditLog](db, "management_audit_log_uuid", "management_audit_log_id"),
	}
}

func (r *managementAuditLogRepository) Create(ctx context.Context, record *ManagementAuditLog) error {
	return r.DB().WithContext(ctx).Create(record).Error
}

func withActorLabels(query *gorm.DB) *gorm.DB {
	return query.
		Select(`
			management_audit_log.*,
			COALESCE(
				NULLIF(profiles.display_name, ''),
				NULLIF(CONCAT_WS(' ', profiles.first_name, profiles.last_name), ''),
				users.username,
				users.email
			) AS actor_user_name,
			COALESCE(NULLIF(clients.display_name, ''), clients.name) AS actor_client_name
		`).
		Joins(`
			LEFT JOIN users
				ON users.user_id = management_audit_log.actor_user_id
				AND users.tenant_id = COALESCE(management_audit_log.actor_tenant_id, management_audit_log.tenant_id)
				AND users.deleted_at IS NULL
		`).
		Joins(`
			LEFT JOIN profiles
				ON profiles.user_id = users.user_id
				AND profiles.is_default = TRUE
				AND profiles.deleted_at IS NULL
		`).
		Joins(`
			LEFT JOIN clients
				ON clients.client_id = management_audit_log.actor_client_id
				AND clients.tenant_id = COALESCE(management_audit_log.actor_tenant_id, management_audit_log.tenant_id)
				AND clients.deleted_at IS NULL
		`)
}

func (r *managementAuditLogRepository) FindPaginated(ctx context.Context, tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error) {
	query := r.DB().WithContext(ctx).Scopes(database.TenantScopeOn("management_audit_log", tenantID))
	if filter.ResourceType != "" {
		query = query.Where("management_audit_log.resource_type = ?", filter.ResourceType)
	}
	if filter.Action != "" {
		query = query.Where("management_audit_log.action = ?", filter.Action)
	}
	if filter.Outcome != "" {
		query = query.Where("management_audit_log.outcome = ?", filter.Outcome)
	}
	if filter.ActorUserID != nil {
		query = query.Where("management_audit_log.actor_user_id = ?", *filter.ActorUserID)
	}

	var total int64
	if err := query.Model(&ManagementAuditLog{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []ManagementAuditLog
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	if err := withActorLabels(query).
		Order(managementAuditLogOrder(filter)).
		Limit(limit).
		Offset((page - 1) * limit).
		Find(&logs).Error; err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

func (r *managementAuditLogRepository) FindByUUIDAndTenantID(ctx context.Context, auditLogUUID uuid.UUID, tenantID int64) (*ManagementAuditLog, error) {
	var log ManagementAuditLog
	err := withActorLabels(r.DB().WithContext(ctx).Where("management_audit_log_uuid = ?", auditLogUUID).
		Scopes(database.TenantScopeOn("management_audit_log", tenantID))).First(&log).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &log, nil
}

// managementAuditLogOrder maps the caller's sort request onto a fixed set of
// columns. An allowlist rather than interpolation: the value arrives straight
// from a query string and would otherwise be an injection point in an ORDER BY,
// which GORM does not parameterise. Anything unrecognised falls back to the
// previous behaviour (newest first).
func managementAuditLogOrder(filter ManagementAuditLogFilter) string {
	sortable := map[string]string{
		"created_at":    "management_audit_log.created_at",
		"action":        "management_audit_log.action",
		"resource_type": "management_audit_log.resource_type",
		"outcome":       "management_audit_log.outcome",
	}
	column, ok := sortable[filter.SortBy]
	if !ok {
		column = "management_audit_log.created_at"
	}
	if strings.EqualFold(filter.SortOrder, "asc") {
		return column + " ASC"
	}
	return column + " DESC"
}
