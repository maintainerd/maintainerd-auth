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
	// FindPaginated returns one page and its total. The total stops at
	// database.CountCap, with estimate true, so a tenant whose log has grown for
	// years does not pay a full count on every page (DAT-027).
	FindPaginated(ctx context.Context, tenantID int64, filter ManagementAuditLogFilter) (logs []ManagementAuditLog, total int64, estimate bool, err error)
	FindByUUIDAndTenantID(ctx context.Context, auditLogUUID uuid.UUID, tenantID int64) (*ManagementAuditLog, error)
	// ListResourceTypes returns the distinct resource types the tenant's log
	// holds, sorted, so a filter can offer every value the list can show.
	ListResourceTypes(ctx context.Context, tenantID int64) ([]string, error)
}

type managementAuditLogRepository struct {
	*BaseRepository[ManagementAuditLog]
}

func NewManagementAuditLogRepository(db *gorm.DB) ManagementAuditLogRepository {
	return &managementAuditLogRepository{
		BaseRepository: database.NewBaseRepository[ManagementAuditLog](db, "management_audit_log_uuid", "management_audit_log_id"),
	}
}

// Create joins the business transaction ctx carries (database.RunInTx), so
// the row commits or rolls back with the change it records (R17). It writes in
// a savepoint there: a failed audit insert must not abort that transaction.
func (r *managementAuditLogRepository) Create(ctx context.Context, record *ManagementAuditLog) error {
	return r.Conn(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(record).Error
	})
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

func (r *managementAuditLogRepository) FindPaginated(ctx context.Context, tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, bool, error) {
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
	// One term, matched against the action OR the resource type (UIX-275).
	query = database.ApplySearch(query, filter.Search, "management_audit_log.action", "management_audit_log.resource_type")

	total, estimate, err := database.CountCapped(ctx, query.Model(&ManagementAuditLog{}))
	if err != nil {
		return nil, 0, false, err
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
		return nil, 0, false, err
	}

	return logs, total, estimate, nil
}

func (r *managementAuditLogRepository) ListResourceTypes(ctx context.Context, tenantID int64) ([]string, error) {
	var types []string
	err := r.DB().WithContext(ctx).
		Model(&ManagementAuditLog{}).
		Scopes(database.TenantScopeOn("management_audit_log", tenantID)).
		Where("management_audit_log.resource_type <> ''").
		Distinct().
		Order("management_audit_log.resource_type ASC").
		Pluck("management_audit_log.resource_type", &types).Error
	if err != nil {
		return nil, err
	}
	return types, nil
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
