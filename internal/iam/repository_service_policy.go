package iam

import (
	"context"
	"errors"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

type ServicePolicyRepositoryGetFilter struct {
	ServiceID *int64
	PolicyID  *int64
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type ServicePolicyRepository interface {
	BaseRepositoryMethods[ServicePolicy]
	FindPaginated(ctx context.Context, filter ServicePolicyRepositoryGetFilter) (*PaginationResult[ServicePolicy], error)
	FindByServiceAndPolicy(ctx context.Context, serviceID int64, policyID int64) (*ServicePolicy, error)
	DeleteByServiceAndPolicy(ctx context.Context, serviceID int64, policyID int64) error
	FindPoliciesByServiceID(ctx context.Context, serviceID int64) ([]Policy, error)
	// FindPolicyDocumentsByServiceID returns the document of every live policy
	// attached to the service, active or not.
	FindPolicyDocumentsByServiceID(ctx context.Context, serviceID int64) ([][]byte, error)
	// FindServicesByPolicyID is gone: zero-caller, and unlike the FindPaginated
	// path it took no tenant filter, so the first caller would have inherited a
	// cross-tenant read. Callers wanting this use
	// serviceRepository.FindServicesByPolicyUUID, which is tenant-scoped.
}

type servicePolicyRepository struct {
	*BaseRepository[ServicePolicy]
}

func NewServicePolicyRepository(db *gorm.DB) ServicePolicyRepository {
	return &servicePolicyRepository{
		BaseRepository: database.NewBaseRepository[ServicePolicy](db, "service_policy_uuid", "service_policy_id"),
	}
}

func (r *servicePolicyRepository) FindByServiceAndPolicy(ctx context.Context, serviceID int64, policyID int64) (*ServicePolicy, error) {
	var servicePolicy ServicePolicy
	err := r.Conn(ctx).Where("service_id = ? AND policy_id = ?", serviceID, policyID).First(&servicePolicy).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &servicePolicy, nil
}

func (r *servicePolicyRepository) DeleteByServiceAndPolicy(ctx context.Context, serviceID int64, policyID int64) error {
	return r.Conn(ctx).Where("service_id = ? AND policy_id = ?", serviceID, policyID).Delete(&ServicePolicy{}).Error
}

func (r *servicePolicyRepository) FindPoliciesByServiceID(ctx context.Context, serviceID int64) ([]Policy, error) {
	var policies []Policy
	err := r.Conn(ctx).Table("policies").
		Joins("INNER JOIN service_policies ON policies.policy_id = service_policies.policy_id").
		Where("service_policies.service_id = ?", serviceID).
		Find(&policies).Error
	return policies, err
}

// FindPolicyDocumentsByServiceID deliberately ignores policies.status: a
// parked policy is still attached and reactivating it is a flip on another
// endpoint, so the client-binding guard must count it. Only a soft-deleted
// policy is gone.
func (r *servicePolicyRepository) FindPolicyDocumentsByServiceID(ctx context.Context, serviceID int64) ([][]byte, error) {
	var docs []string
	err := r.Conn(ctx).Model(&ServicePolicy{}).
		Joins("JOIN policies ON policies.policy_id = service_policies.policy_id").
		Where("service_policies.service_id = ? AND policies.deleted_at IS NULL", serviceID).
		Pluck("policies.document", &docs).Error
	out := make([][]byte, len(docs))
	for i, d := range docs {
		out[i] = []byte(d)
	}
	return out, err
}

// servicePolicySortColumns is this table's own sort allowlist. The global set in
// platform/database is a union across every table — it contains name, status,
// email and updated_at, none of which exist on the `service_policies` join
// table — so GET ...?sort_by=name reached Postgres as an undefined column
// (42703) and surfaced as a 500 rather than a 400.
var servicePolicySortColumns = map[string]struct{}{
	"created_at": {}, "service_id": {}, "policy_id": {},
}

func (r *servicePolicyRepository) FindPaginated(ctx context.Context, filter ServicePolicyRepositoryGetFilter) (*PaginationResult[ServicePolicy], error) {
	query := r.Conn(ctx).Model(&ServicePolicy{})

	// Apply filters
	if filter.ServiceID != nil {
		query = query.Where("service_id = ?", *filter.ServiceID)
	}
	if filter.PolicyID != nil {
		query = query.Where("policy_id = ?", *filter.PolicyID)
	}

	query = query.Order(database.SanitizeOrderIn(servicePolicySortColumns, filter.SortBy, filter.SortOrder, "created_at DESC"))
	return database.PaginateQuery[ServicePolicy](query, filter.Page, filter.Limit)
}
