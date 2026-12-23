package federation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"gorm.io/gorm"
)

// workloadIdentityFederationSortColumns is this table's own sort allowlist. The
// global set in platform/database is a union across every table, so it contains
// columns this table does not have — status, email, identifier, is_default,
// event_type and 16 others. Ordering by one of those reached Postgres as an
// undefined column and surfaced as a 500 rather than a 400.
var workloadIdentityFederationSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "is_active": {},
	"issuer_url": {}, "audience": {}, "subject_claim": {},
	"subject_pattern": {}, "tenant_id": {}, "client_id": {},
}

// WorkloadIdentityFederationRepositoryGetFilter holds query parameters for
// paginated workload identity federation lookups.
type WorkloadIdentityFederationRepositoryGetFilter struct {
	TenantID  *int64
	Name      *string
	IsActive  *bool
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

// WorkloadIdentityFederationRepository defines persistence operations for the
// workload_identity_federations entity.
type WorkloadIdentityFederationRepository interface {
	BaseRepositoryMethods[WorkloadIdentityFederation]
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*WorkloadIdentityFederation, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	FindByUUIDAndTenantID(ctx context.Context, federationUUID uuid.UUID, tenantID int64) (*WorkloadIdentityFederation, error)
	FindPaginated(ctx context.Context, filter WorkloadIdentityFederationRepositoryGetFilter) (*PaginationResult[WorkloadIdentityFederation], error)
	// FindActiveByIssuer returns every active (non-deleted) federation that
	// trusts the given issuer_url, across tenants. The token-exchange flow uses
	// this to resolve which federation (if any) a presented external token maps
	// to before verifying its signature.
	FindActiveByIssuer(ctx context.Context, issuerURL string) ([]WorkloadIdentityFederation, error)
	// DeleteByClientID soft-deletes every federation of the client. It joins the
	// transaction ctx carries, so a client delete removes the trust rules with it.
	DeleteByClientID(ctx context.Context, tenantID, clientID int64) error
}

type workloadIdentityFederationRepository struct {
	*BaseRepository[WorkloadIdentityFederation]
}

// NewWorkloadIdentityFederationRepository creates a new repository backed by db.
func NewWorkloadIdentityFederationRepository(db *gorm.DB) WorkloadIdentityFederationRepository {
	return &workloadIdentityFederationRepository{
		BaseRepository: database.NewBaseRepository[WorkloadIdentityFederation](
			db, "workload_identity_federation_uuid", "workload_identity_federation_id",
		),
	}
}

// FindByUUIDAndTenantID retrieves a single federation by UUID scoped to a
// tenant. Returns nil, nil when no record exists.
func (r *workloadIdentityFederationRepository) FindByUUIDAndTenantID(ctx context.Context, federationUUID uuid.UUID, tenantID int64) (*WorkloadIdentityFederation, error) {
	var federation WorkloadIdentityFederation
	err := r.Conn(ctx).
		Where("workload_identity_federation_uuid = ?", federationUUID).Scopes(database.TenantScope(tenantID)).
		First(&federation).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &federation, nil
}

// FindPaginated retrieves paginated federations with tenant scoping.
func (r *workloadIdentityFederationRepository) FindPaginated(ctx context.Context, filter WorkloadIdentityFederationRepositoryGetFilter) (*PaginationResult[WorkloadIdentityFederation], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&WorkloadIdentityFederation{}).
		Scopes(database.TenantScope(*filter.TenantID))

	query = database.ApplyILike(query, "name", filter.Name)
	if filter.IsActive != nil {
		query = query.Where("is_active = ?", *filter.IsActive)
	}

	query = query.Order(database.SanitizeOrderIn(workloadIdentityFederationSortColumns, filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[WorkloadIdentityFederation](query, filter.Page, filter.Limit)
}

// FindActiveByIssuer returns all active, non-deleted federations trusting the
// given issuer_url.
func (r *workloadIdentityFederationRepository) FindActiveByIssuer(ctx context.Context, issuerURL string) ([]WorkloadIdentityFederation, error) {
	var federations []WorkloadIdentityFederation
	// Deterministic order. The exchange path resolves a tenant from these rows, so
	// leaving the order to Postgres meant the winning federation could change after
	// a routine UPDATE rewrote a tuple — a silent, config-free change of behaviour
	// on an unauthenticated endpoint.
	err := r.Conn(ctx).
		Where("issuer_url = ? AND is_active = ?", issuerURL, true).
		Order("workload_identity_federation_id ASC").
		Find(&federations).Error
	if err != nil {
		return nil, err
	}
	return federations, nil
}

// DeleteByClientID soft-deletes the client's federations (IAM-043). The table's
// ON DELETE CASCADE never fires because clients are soft-deleted, so the client
// domain calls this in its own delete transaction.
func (r *workloadIdentityFederationRepository) DeleteByClientID(ctx context.Context, tenantID, clientID int64) error {
	return r.Conn(ctx).Scopes(database.TenantScope(tenantID)).
		Where("client_id = ?", clientID).
		Delete(&WorkloadIdentityFederation{}).Error
}
