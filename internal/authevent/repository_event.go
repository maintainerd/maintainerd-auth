package authevent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"gorm.io/gorm"
)

// AuthEventRepositoryGetFilter holds filter, sort, and pagination options
// for paginated auth event queries.
type AuthEventRepositoryGetFilter struct {
	TenantID     *int64
	ActorUserID  *int64
	TargetUserID *int64
	UserUUID     *string
	Category     *string
	EventType    *string
	// IPAddress backs the "or IP" half of the console's search box, which sent
	// the param but had nothing reading it — searching by IP silently returned
	// every event.
	IPAddress *string
	// Search is one free-text term matched (case-insensitive prefix, OR)
	// against the event type and the address, as the console's one search box.
	Search *string
	// SearchUserIDs are the users the search term names; the service sets it.
	SearchUserIDs []int64
	Severity      *string
	Result        *string
	DateFrom      *time.Time
	DateTo        *time.Time
	SortBy        string
	SortOrder     string
	Page          int
	Limit         int
	Cursor        *int64
}

// AuthEventRepository defines persistence operations for auth events.
type AuthEventRepository interface {
	BaseRepositoryMethods[AuthEvent]
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*AuthEvent, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*AuthEvent, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	FindPaginated(ctx context.Context, filter AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error)
	FindByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) (*AuthEvent, error)
	FindByDateRange(ctx context.Context, tenantID int64, from, to time.Time) ([]AuthEvent, error)
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
	DeleteExpiredByAuditConfig(ctx context.Context, now time.Time, defaultRetentionDays int) (int64, error)
	CountByEventType(ctx context.Context, eventType string, tenantID int64) (int64, error)
	CountByEventTypeSince(ctx context.Context, eventType string, tenantID int64, since time.Time) (int64, error)
}

type authEventRepository struct {
	*BaseRepository[AuthEvent]
}

// NewAuthEventRepository creates a new AuthEventRepository backed by the supplied DB.
func NewAuthEventRepository(db *gorm.DB) AuthEventRepository {
	return &authEventRepository{
		BaseRepository: database.NewBareCreateRepository[AuthEvent](db, "auth_event_uuid", "auth_event_id"),
	}
}

func (r *authEventRepository) CreateOrUpdate(ctx context.Context, _ *AuthEvent) (*AuthEvent, error) {
	return nil, errors.New("auth events are append-only; use Create")
}

func (r *authEventRepository) UpdateByUUID(ctx context.Context, _ any, _ any) (*AuthEvent, error) {
	return nil, errors.New("auth events are immutable and cannot be updated")
}

func (r *authEventRepository) UpdateByID(ctx context.Context, _ any, _ any) (*AuthEvent, error) {
	return nil, errors.New("auth events are immutable and cannot be updated")
}

func (r *authEventRepository) DeleteByUUID(ctx context.Context, _ any) error {
	return errors.New("auth events can only be deleted by retention or tenant deletion")
}

func (r *authEventRepository) DeleteByID(ctx context.Context, _ any) error {
	return errors.New("auth events can only be deleted by retention or tenant deletion")
}

// FindPaginated returns a page of auth events filtered by the supplied criteria.
func (r *authEventRepository) FindPaginated(ctx context.Context, filter AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&AuthEvent{})

	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	if filter.ActorUserID != nil {
		query = query.Where("actor_user_id = ?", *filter.ActorUserID)
	}
	if filter.TargetUserID != nil {
		query = query.Where("target_user_id = ?", *filter.TargetUserID)
	}
	if filter.UserUUID != nil && *filter.UserUUID != "" {
		// Events where this user is either the actor or the subject.
		query = query.Where(
			"actor_user_id = (SELECT user_id FROM users WHERE user_uuid = ?) OR target_user_id = (SELECT user_id FROM users WHERE user_uuid = ?)",
			*filter.UserUUID, *filter.UserUUID,
		)
	}
	if filter.Category != nil && *filter.Category != "" {
		query = query.Where("category = ?", *filter.Category)
	}
	if filter.EventType != nil && *filter.EventType != "" {
		// Prefix match, not equality. The console labels this box "Search events
		// by type or IP", but an exact match means a partial type like "logi"
		// returns nothing — so the search box only ever worked if you typed a
		// full event type from memory.
		query = query.Where("event_type ILIKE ?", database.EscapeLike(*filter.EventType)+"%")
	}
	if filter.IPAddress != nil && *filter.IPAddress != "" {
		// ip_address is INET, so cast before text matching.
		query = query.Where("host(ip_address) ILIKE ?", database.EscapeLike(*filter.IPAddress)+"%")
	}
	if filter.Search != nil && *filter.Search != "" {
		// One term, any field (UIX-275): the per-field params above AND, so
		// the console's single box matched nothing. ip_address is INET, so cast.
		like := database.EscapeLike(*filter.Search) + "%"
		if len(filter.SearchUserIDs) > 0 {
			query = query.Where(`(event_type ILIKE ? ESCAPE '\' OR host(ip_address) ILIKE ? ESCAPE '\' OR actor_user_id IN ? OR target_user_id IN ?)`,
				like, like, filter.SearchUserIDs, filter.SearchUserIDs)
		} else {
			query = query.Where(`(event_type ILIKE ? ESCAPE '\' OR host(ip_address) ILIKE ? ESCAPE '\')`, like, like)
		}
	}
	if filter.Severity != nil && *filter.Severity != "" {
		query = query.Where("severity = ?", *filter.Severity)
	}
	if filter.Result != nil && *filter.Result != "" {
		query = query.Where("result = ?", *filter.Result)
	}
	if filter.DateFrom != nil {
		query = query.Where("created_at >= ?", *filter.DateFrom)
	}
	if filter.DateTo != nil {
		query = query.Where("created_at <= ?", *filter.DateTo)
	}

	// No caller-chosen ORDER BY: any other leading sort made pages skip or
	// repeat rows (DAT-011). sort_by/sort_order are ignored here.

	// The total stops counting at database.CountCap, as the user list does
	// (DAT-024). An exact count(*) read every event of the tenant on each list
	// call: seconds at 5M rows (DAT-025). Counted before ORDER BY, so the capped
	// subquery does not sort.
	total, estimate, err := database.CountCapped(ctx, query)
	if err != nil {
		return nil, err
	}

	if filter.Cursor == nil {
		// Page mode, which the console and gRPC use: OFFSET by page, newest
		// first. created_at leads so idx_auth_events_tenant_created serves the
		// sort; auth_event_id breaks ties so no row is repeated or skipped.
		return pageAuthEvents(query.Order("created_at DESC, auth_event_id DESC"), filter.Page, filter.Limit, total, estimate)
	}

	rows, nextCursor, err := database.PaginateKeyset[AuthEvent](query, *filter.Cursor, filter.Limit, "auth_event_id", func(e AuthEvent) int64 { return e.AuthEventID })
	if err != nil {
		return nil, err
	}

	return &PaginationResult[AuthEvent]{
		Data:            rows,
		Total:           total,
		Limit:           filter.Limit,
		NextCursor:      nextCursor,
		TotalIsEstimate: estimate,
	}, nil
}

// pageAuthEvents cuts one OFFSET page of the ordered query; total and estimate
// come from CountCapped.
func pageAuthEvents(query *gorm.DB, page, limit int, total int64, estimate bool) (*PaginationResult[AuthEvent], error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = pagination.DefaultPageSize
	}
	var rows []AuthEvent
	if err := query.Limit(limit).Offset((page - 1) * limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	totalPages := pagination.TotalOmitted
	if total != pagination.TotalOmitted {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}
	return &PaginationResult[AuthEvent]{
		Data: rows, Total: total, Page: page, Limit: limit, TotalPages: totalPages,
		TotalIsEstimate: estimate,
	}, nil
}

// FindByUUIDAndTenantID retrieves a single auth event by UUID scoped to a tenant.
func (r *authEventRepository) FindByUUIDAndTenantID(ctx context.Context, uuid string, tenantID int64) (*AuthEvent, error) {
	var event AuthEvent
	err := r.Conn(ctx).
		Where("auth_event_uuid = ?", uuid).Scopes(database.TenantScope(tenantID)).
		First(&event).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &event, nil
}

// FindByDateRange returns all auth events within the given time range for a tenant.
func (r *authEventRepository) FindByDateRange(ctx context.Context, tenantID int64, from, to time.Time) ([]AuthEvent, error) {
	var events []AuthEvent
	err := r.Conn(ctx).
		Where("created_at BETWEEN ? AND ?", from, to).Scopes(database.TenantScope(tenantID)).
		Order("created_at DESC").
		Find(&events).Error
	return events, err
}

// DeleteOlderThan removes auth events older than the cutoff and returns the count deleted.
func (r *authEventRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	var rowsAffected int64
	err := r.Conn(ctx).Transaction(func(tx *gorm.DB) error {
		if err := allowAuthEventDelete(tx, "retention"); err != nil {
			return err
		}
		result := tx.
			Where("created_at < ?", cutoff).
			Delete(&AuthEvent{})
		rowsAffected = result.RowsAffected
		return result.Error
	})
	return rowsAffected, err
}

// DeleteExpiredByAuditConfig removes auth events according to each tenant's
// tenant_settings.audit_config.retention_days value. Missing/invalid values use
// the provided default retention.
func (r *authEventRepository) DeleteExpiredByAuditConfig(ctx context.Context, now time.Time, defaultRetentionDays int) (int64, error) {
	// Bounded batches, one short transaction each: a single DELETE over every
	// partition held one huge transaction for hours on a big table (DAT-011).
	// The created_at < now - 1 day floor lets the planner skip the newest
	// partition, since no tenant keeps less than a day.
	var total int64
	for {
		var n int64
		err := r.Conn(ctx).Transaction(func(tx *gorm.DB) error {
			if err := allowAuthEventDelete(tx, "retention"); err != nil {
				return err
			}
			result := tx.Exec(`
			DELETE FROM auth_events
			WHERE (auth_event_id, created_at) IN (
				SELECT e.auth_event_id, e.created_at
				FROM auth_events e
				LEFT JOIN tenant_settings ts ON ts.tenant_id = e.tenant_id
				WHERE e.created_at < ?::timestamptz - INTERVAL '1 day'
				  AND e.created_at < ?::timestamptz - GREATEST(COALESCE(
					  CASE WHEN ts.audit_config->>'retention_days' ~ '^[0-9]{1,5}$'
						  THEN (ts.audit_config->>'retention_days')::integer END,
					  ?), 1) * INTERVAL '1 day'
				LIMIT ?)
		`, now, now, defaultRetentionDays, database.CleanupBatchSize)
			n = result.RowsAffected
			return result.Error
		})
		total += n
		if err != nil {
			return total, err
		}
		if n < int64(database.CleanupBatchSize) {
			return total, nil
		}
	}
}

func allowAuthEventDelete(tx *gorm.DB, reason string) error {
	return tx.Exec("SELECT set_config('maintainerd.allow_auth_event_delete', ?, true)", reason).Error
}

// CountByEventType returns the number of events matching the event type within a tenant.
func (r *authEventRepository) CountByEventType(ctx context.Context, eventType string, tenantID int64) (int64, error) {
	var count int64
	err := r.Conn(ctx).
		Model(&AuthEvent{}).
		Where("event_type = ?", eventType).Scopes(database.TenantScope(tenantID)).
		Count(&count).Error
	return count, err
}

// CountByEventTypeSince counts a tenant's events of one type created at or after since.
func (r *authEventRepository) CountByEventTypeSince(ctx context.Context, eventType string, tenantID int64, since time.Time) (int64, error) {
	var count int64
	err := r.Conn(ctx).
		Model(&AuthEvent{}).
		Where("event_type = ? AND created_at >= ?", eventType, since).Scopes(database.TenantScope(tenantID)).
		Count(&count).Error
	return count, err
}
