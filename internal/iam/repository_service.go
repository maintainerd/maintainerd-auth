package iam

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type ServiceRepositoryGetFilter struct {
	Search      *string
	Name        *string
	DisplayName *string
	Description *string
	Version     *string
	TenantID    *int64
	IsSystem    *bool
	Status      []string
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type ServiceRepository interface {
	BaseRepositoryMethods[Service]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Service, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	UpdateByID(ctx context.Context, id any, updatedData any) (*Service, error)
	FindByName(ctx context.Context, serviceName string) (*Service, error)
	FindByNameAndTenantID(ctx context.Context, serviceName string, tenantID int64) (*Service, error)
	FindByTenantID(ctx context.Context, tenantID int64) ([]Service, error)
	FindPaginated(ctx context.Context, filter ServiceRepositoryGetFilter) (*PaginationResult[Service], error)
	FindServicesByPolicyUUID(ctx context.Context, policyUUID uuid.UUID, filter ServiceRepositoryGetFilter) (*PaginationResult[Service], error)
	SetStatusByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64, status string) error
	CountPoliciesByServiceID(ctx context.Context, serviceID int64) (int64, error)
	CountPoliciesByServiceIDs(ctx context.Context, serviceIDs []int64) (map[int64]int64, error)
	// CountByStatus counts the tenant's live services; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
	// FindNameByID returns the name of the tenant's live service, or "" when it has none.
	FindNameByID(ctx context.Context, serviceID, tenantID int64) (string, error)
}

type serviceRepository struct {
	*BaseRepository[Service]
}

func NewServiceRepository(db *gorm.DB) ServiceRepository {
	return &serviceRepository{
		BaseRepository: database.NewBaseRepository[Service](db, "service_uuid", "service_id"),
	}
}

// serviceSortColumns is this table's own sort allowlist. The global set in
// platform/database is a union across every table, so it contains columns
// `services` does not have — email, username, identifier, client_id, type and 15
// others. Ordering by one of those reached Postgres as an undefined column (42703)
// and surfaced as a 500 rather than a 400. It also OMITS display_name, which this
// table does have, so that sort silently fell back to created_at.
var serviceSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "display_name": {},
	"version": {}, "status": {}, "is_system": {}, "tenant_id": {},
}

func (r *serviceRepository) FindByName(ctx context.Context, serviceName string) (*Service, error) {
	var service Service
	err := r.Conn(ctx).Where("name = ?", serviceName).First(&service).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &service, nil
}

func (r *serviceRepository) FindByNameAndTenantID(ctx context.Context, serviceName string, tenantID int64) (*Service, error) {
	var service Service
	err := r.Conn(ctx).
		Where("LOWER(services.name) = LOWER(?)", serviceName).Scopes(database.TenantScopeOn("services", tenantID)).
		First(&service).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &service, nil
}

func (r *serviceRepository) FindByTenantID(ctx context.Context, tenantID int64) ([]Service, error) {
	var services []Service
	err := r.Conn(ctx).
		Scopes(database.TenantScopeOn("services", tenantID)).
		Find(&services).Error
	return services, err
}

func (r *serviceRepository) FindPaginated(ctx context.Context, filter ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&Service{})

	// Filters with LIKE
	query = database.ApplySearch(query, filter.Search, "name", "display_name", "description", "version")
	query = database.ApplyILike(query, "name", filter.Name)
	query = database.ApplyILike(query, "display_name", filter.DisplayName)
	query = database.ApplyILike(query, "description", filter.Description)
	query = database.ApplyILike(query, "version", filter.Version)

	// Filters with exact match
	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScopeOn("services", *filter.TenantID))
	}
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}

	// Sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrderIn(serviceSortColumns, filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[Service](query, filter.Page, filter.Limit)
}

func (r *serviceRepository) FindServicesByPolicyUUID(ctx context.Context, policyUUID uuid.UUID, filter ServiceRepositoryGetFilter) (*PaginationResult[Service], error) {
	// Required, exactly as in FindPaginated: this query had no tenant predicate at
	// all, so GET /policies/{uuid}/services returned another tenant's service
	// names, UUIDs and descriptions whenever the policy UUID reached it.
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&Service{}).
		Joins("INNER JOIN service_policies ON services.service_id = service_policies.service_id").
		Joins("INNER JOIN policies ON service_policies.policy_id = policies.policy_id").
		Where("policies.policy_uuid = ?", policyUUID).
		Scopes(database.TenantScopeOn("services", *filter.TenantID))

	// Apply filters with LIKE
	query = database.ApplyILike(query, "services.name", filter.Name)
	query = database.ApplyILike(query, "services.display_name", filter.DisplayName)
	query = database.ApplyILike(query, "services.description", filter.Description)
	query = database.ApplyILike(query, "services.version", filter.Version)

	// Status filter (multiple values)
	if len(filter.Status) > 0 {
		query = query.Where("services.status IN ?", filter.Status)
	}

	// Boolean filters
	if filter.IsSystem != nil {
		query = query.Where("services.is_system = ?", *filter.IsSystem)
	}

	// Apply sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrderInPrefixed(serviceSortColumns, "services.", filter.SortBy, filter.SortOrder, "services.created_at DESC"))

	return database.PaginateQuery[Service](query, filter.Page, filter.Limit)
}

// SetStatusByUUID is tenant-scoped, matching apiRepository and policyRepository.
// It previously had no tenant predicate — an unscoped cross-tenant writer sitting in
// the interface. It currently has no caller (the service layer goes through
// CreateOrUpdate), but an unusable-safely method is worse than an unused one.
func (r *serviceRepository) SetStatusByUUID(ctx context.Context, serviceUUID uuid.UUID, tenantID int64, status string) error {
	return r.Conn(ctx).Model(&Service{}).
		Where("service_uuid = ?", serviceUUID).Scopes(database.TenantScope(tenantID)).
		Update("status", status).Error
}

// CountPoliciesByServiceIDs counts a page of services' policies in one grouped query.
func (r *serviceRepository) CountPoliciesByServiceIDs(ctx context.Context, serviceIDs []int64) (map[int64]int64, error) {
	return countGrouped(r.Conn(ctx).Model(&ServicePolicy{}).Where("service_id IN ?", serviceIDs))
}

// countGrouped runs "SELECT service_id, COUNT(*) ... GROUP BY service_id" on q.
func countGrouped(q *gorm.DB) (map[int64]int64, error) {
	var rows []struct {
		ServiceID int64
		Count     int64
	}
	if err := q.Select("service_id, COUNT(*) AS count").Group("service_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	counts := make(map[int64]int64, len(rows))
	for _, r := range rows {
		counts[r.ServiceID] = r.Count
	}
	return counts, nil
}

func (r *serviceRepository) CountPoliciesByServiceID(ctx context.Context, serviceID int64) (int64, error) {
	var count int64
	err := r.Conn(ctx).Model(&ServicePolicy{}).
		Where("service_id = ?", serviceID).
		Count(&count).Error
	return count, err
}

func (r *serviceRepository) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return database.CountByStatus(r.Conn(ctx).Model(&Service{}).Scopes(database.TenantScope(tenantID)), "status", status)
}

func (r *serviceRepository) FindNameByID(ctx context.Context, serviceID, tenantID int64) (string, error) {
	var names []string
	err := r.Conn(ctx).Model(&Service{}).Where("service_id = ?", serviceID).Scopes(database.TenantScope(tenantID)).
		Limit(1).Pluck("name", &names).Error
	if err != nil || len(names) == 0 {
		return "", err
	}
	return names[0], nil
}
