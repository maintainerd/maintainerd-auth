package secpolicy

import (
	"context"
	"fmt"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// IPRestrictionRuleRepositoryGetFilter holds filter, pagination, and sorting
// parameters for paginated IP restriction rule queries.
type IPRestrictionRuleRepositoryGetFilter struct {
	TenantID    *int64
	Type        *string
	Status      []string
	IPAddress   *string
	Description *string
	CreatedBy   *int64
	UpdatedBy   *int64
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

// IPRestrictionRuleRepository defines persistence operations for IP restriction
// rules.
type IPRestrictionRuleRepository interface {
	BaseRepositoryMethods[IPRestrictionRule]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*IPRestrictionRule, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*IPRestrictionRule, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByTenantID(ctx context.Context, tenantID int64) ([]IPRestrictionRule, error)
	FindByTenantIDAndStatus(ctx context.Context, tenantID int64, status string) ([]IPRestrictionRule, error)
	FindByTenantIDAndType(ctx context.Context, tenantID int64, ruleType string) ([]IPRestrictionRule, error)
	FindPaginated(ctx context.Context, filter IPRestrictionRuleRepositoryGetFilter) (*PaginationResult[IPRestrictionRule], error)
}

type ipRestrictionRuleRepository struct {
	*BaseRepository[IPRestrictionRule]
}

// NewIPRestrictionRuleRepository creates a new IPRestrictionRuleRepository
// backed by the given database connection.
func NewIPRestrictionRuleRepository(db *gorm.DB) IPRestrictionRuleRepository {
	return &ipRestrictionRuleRepository{
		BaseRepository: database.NewBaseRepository[IPRestrictionRule](db, "ip_restriction_rule_uuid", "ip_restriction_rule_id"),
	}
}

// FindByTenantID returns all IP restriction rules belonging to the given tenant.
func (r *ipRestrictionRuleRepository) FindByTenantID(ctx context.Context, tenantID int64) ([]IPRestrictionRule, error) {
	var rules []IPRestrictionRule
	err := r.Conn(ctx).Scopes(database.TenantScope(tenantID)).Find(&rules).Error
	if err != nil {
		return nil, err
	}
	return rules, nil
}

// FindByTenantIDAndStatus returns all IP restriction rules for a tenant
// filtered by status.
func (r *ipRestrictionRuleRepository) FindByTenantIDAndStatus(ctx context.Context, tenantID int64, status string) ([]IPRestrictionRule, error) {
	var rules []IPRestrictionRule
	err := r.Conn(ctx).Where("status = ?", status).Scopes(database.TenantScope(tenantID)).Find(&rules).Error
	if err != nil {
		return nil, err
	}
	return rules, nil
}

// FindByTenantIDAndType returns all IP restriction rules for a tenant
// filtered by rule type.
func (r *ipRestrictionRuleRepository) FindByTenantIDAndType(ctx context.Context, tenantID int64, ruleType string) ([]IPRestrictionRule, error) {
	var rules []IPRestrictionRule
	err := r.Conn(ctx).Where("type = ?", ruleType).Scopes(database.TenantScope(tenantID)).Find(&rules).Error
	if err != nil {
		return nil, err
	}
	return rules, nil
}

// FindPaginated returns a paginated, filtered, and sorted list of IP
// restriction rules.
func (r *ipRestrictionRuleRepository) FindPaginated(ctx context.Context, filter IPRestrictionRuleRepositoryGetFilter) (*PaginationResult[IPRestrictionRule], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&IPRestrictionRule{})

	// Apply filters
	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	if filter.Type != nil {
		query = query.Where("type = ?", *filter.Type)
	}
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	query = applyIPRuleTextFilters(query, filter.IPAddress, filter.Description)
	if filter.CreatedBy != nil {
		query = query.Where("created_by = ?", *filter.CreatedBy)
	}
	if filter.UpdatedBy != nil {
		query = query.Where("updated_by = ?", *filter.UpdatedBy)
	}

	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[IPRestrictionRule](query, filter.Page, filter.Limit)
}

// ipRuleAddressColumn is ip_address as text. The column is INET, and LOWER() on
// INET is a Postgres error, so a text filter on it answered 500 (PLT-050). The
// ::text form keeps a CIDR's prefix length ("10.0.0.0/24"), which host() drops.
const ipRuleAddressColumn = "ip_address::text"

// applyIPRuleTextFilters applies the address and description filters. The tab's
// search box sends one term as both, meaning "an address or a description that
// contains it", so equal terms are OR-ed; different terms are two filters that
// must both match.
func applyIPRuleTextFilters(query *gorm.DB, ipAddress, description *string) *gorm.DB {
	if ipAddress != nil && description != nil && *ipAddress != "" && strings.EqualFold(*ipAddress, *description) {
		return database.ApplySearch(query, ipAddress, ipRuleAddressColumn, "description")
	}
	query = database.ApplySearch(query, ipAddress, ipRuleAddressColumn)
	return database.ApplyILike(query, "description", description)
}
