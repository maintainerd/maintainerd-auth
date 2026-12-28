package idp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// idpSafeColumns lists every identity_providers column EXCEPT the encrypted
// secret columns. Admin read/list paths select these explicitly so the secret
// never even loads into memory — the secret is write-only and only the
// federation/broker flows (which fetch the full row) ever decrypt it.
var idpSafeColumns = []string{
	"identity_provider_id",
	"identity_provider_uuid",
	"tenant_id",
	"name",
	"display_name",
	"provider",
	"provider_type",
	"identifier",
	"issuer",
	"provider_client_id",
	"allow_jit_provisioning",
	"allow_registration",
	"allow_token_federation",
	"allow_token_exchange",
	"config",
	"status",
	"is_default",
	"is_system",
	"created_by",
	"updated_by",
	"created_at",
	"updated_at",
	"deleted_at",
}

type IdentityProviderRepositoryGetFilter struct {
	Search       *string
	Name         *string
	DisplayName  *string
	Provider     []string
	ProviderType *string
	Identifier   *string
	TenantID     *int64
	Status       []string
	IsDefault    *bool
	IsSystem     *bool
	Page         int
	Limit        int
	SortBy       string
	SortOrder    string
}

type IdentityProviderRepository interface {
	BaseRepositoryMethods[IdentityProvider]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*IdentityProvider, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]IdentityProvider, error)
	FindAll(ctx context.Context, preloads ...string) ([]IdentityProvider, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*IdentityProvider, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*IdentityProvider, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*IdentityProvider, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[IdentityProvider], error)
	FindByName(ctx context.Context, name string, tenantID int64) (*IdentityProvider, error)
	FindByIdentifier(ctx context.Context, identifier string) (*IdentityProvider, error)
	// FindFederatedByIssuerAndAudiences returns the active, federation-enabled
	// providers with this issuer that allow one of audiences, at most two. An
	// issuer is unique only per tenant (uq_identity_providers_issuer), so the
	// (issuer, audience) pair selects the tenant; a caller treats two rows as
	// ambiguous, never picks one (MTN-014).
	FindFederatedByIssuerAndAudiences(ctx context.Context, issuer string, audiences []string) ([]IdentityProvider, error)
	// FindByUUIDSafe reads a provider by UUID without selecting the encrypted
	// secret columns. Used by admin get/read paths so the secret never loads.
	FindByUUIDSafe(ctx context.Context, uuidVal any, preloads ...string) (*IdentityProvider, error)
	// LockByUUID row-locks the provider (FOR UPDATE) for the rest of the
	// caller's transaction; a no-op when the row does not exist.
	LockByUUID(ctx context.Context, uuidVal any) error
	FindDefaultByTenantID(ctx context.Context, tenantID int64) (*IdentityProvider, error)
	// FindSystemByTenantID returns the tenant's built-in system identity provider
	// (is_system = true). This is the authoritative way to identify the built-in
	// maintainerd provider, distinct from any external "maintainerd" provider
	// federated in as an enterprise IdP. Returns (nil, nil) when none exists.
	FindSystemByTenantID(ctx context.Context, tenantID int64) (*IdentityProvider, error)
	// FindByTenantAndProvider returns the active provider record matching the
	// tenant and provider slug (e.g. "google", "cognito").
	FindByTenantAndProvider(ctx context.Context, tenantID int64, provider string) (*IdentityProvider, error)
	// FindAllByTenantID returns every provider configured for a tenant.
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]IdentityProvider, error)
	FindPaginated(ctx context.Context, filter IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error)
	// CountByStatus counts the tenant's live identity providers; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
}

type identityProviderRepository struct {
	*BaseRepository[IdentityProvider]
}

func NewIdentityProviderRepository(db *gorm.DB) IdentityProviderRepository {
	return &identityProviderRepository{
		BaseRepository: database.NewBaseRepository[IdentityProvider](db, "identity_provider_uuid", "identity_provider_id"),
	}
}

func (r *identityProviderRepository) FindByName(ctx context.Context, name string, tenantID int64) (*IdentityProvider, error) {
	var provider IdentityProvider
	err := r.Conn(ctx).
		Where("name = ?", name).Scopes(database.TenantScope(tenantID)).
		First(&provider).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &provider, err
}

func (r *identityProviderRepository) FindByIdentifier(ctx context.Context, identifier string) (*IdentityProvider, error) {
	var provider IdentityProvider
	err := r.Conn(ctx).
		Where("identifier = ?", identifier).
		First(&provider).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &provider, nil
}

func (r *identityProviderRepository) LockByUUID(ctx context.Context, uuidVal any) error {
	return r.Conn(ctx).Exec("SELECT 1 FROM identity_providers WHERE identity_provider_uuid = ? FOR UPDATE", uuidVal).Error
}

func (r *identityProviderRepository) FindFederatedByIssuerAndAudiences(ctx context.Context, issuer string, audiences []string) ([]IdentityProvider, error) {
	if issuer == "" || len(audiences) == 0 {
		return nil, nil
	}
	var providers []IdentityProvider
	err := r.Conn(ctx).
		Where("issuer = ? AND status = ? AND allow_token_federation AND deleted_at IS NULL", issuer, shared.StatusActive).
		Where("identity_provider_id IN (SELECT identity_provider_id FROM identity_provider_allowed_audiences WHERE audience IN ? AND deleted_at IS NULL)", audiences).
		Order("identity_provider_id").
		Limit(2).
		Find(&providers).Error
	return providers, err
}

func (r *identityProviderRepository) FindByUUIDSafe(ctx context.Context, uuidVal any, preloads ...string) (*IdentityProvider, error) {
	query := r.Conn(ctx).Select(idpSafeColumns)
	for _, p := range preloads {
		query = query.Preload(p)
	}
	var provider IdentityProvider
	err := query.Where("identity_provider_uuid = ?", uuidVal).First(&provider).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &provider, nil
}

func (r *identityProviderRepository) FindDefaultByTenantID(ctx context.Context, tenantID int64) (*IdentityProvider, error) {
	var provider IdentityProvider
	err := r.Conn(ctx).
		Where("is_default = true").Scopes(database.TenantScope(tenantID)).
		First(&provider).Error
	return &provider, err
}

func (r *identityProviderRepository) FindSystemByTenantID(ctx context.Context, tenantID int64) (*IdentityProvider, error) {
	var provider IdentityProvider
	err := r.Conn(ctx).
		Where("is_system = true").Scopes(database.TenantScope(tenantID)).
		First(&provider).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &provider, nil
}

func (r *identityProviderRepository) FindPaginated(ctx context.Context, filter IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error) {
	if filter.TenantID == nil || *filter.TenantID == 0 {
		return nil, fmt.Errorf("tenant_id is required")
	}

	query := r.Conn(ctx).Model(&IdentityProvider{}).Select(idpSafeColumns)

	// Search across name, display_name, identifier with OR
	if filter.Search != nil && *filter.Search != "" {
		like := "%" + database.EscapeLike(strings.ToLower(*filter.Search)) + "%"
		query = query.Where(
			"LOWER(identity_providers.name) LIKE ? OR LOWER(identity_providers.display_name) LIKE ? OR LOWER(identity_providers.identifier) LIKE ?",
			like, like, like,
		)
	} else {
		query = database.ApplyILike(query, "identity_providers.name", filter.Name)
		query = database.ApplyILike(query, "identity_providers.display_name", filter.DisplayName)
	}

	// Filters with exact match
	if len(filter.Provider) > 0 {
		query = query.Where("provider IN ?", filter.Provider)
	}
	if filter.ProviderType != nil {
		query = query.Where("provider_type = ?", *filter.ProviderType)
	}
	if filter.Identifier != nil {
		query = query.Where("identifier = ?", *filter.Identifier)
	}
	if filter.TenantID != nil {
		query = query.Scopes(database.TenantScope(*filter.TenantID))
	}
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.IsDefault != nil {
		query = query.Where("is_default = ?", *filter.IsDefault)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}

	// Sorting — protected against SQL injection via allowlist. EmailDomains is
	// intentionally NOT preloaded on the list path (it is returned on get/detail);
	// keeping list lean avoids an N-row child fan-out query.
	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC")).Preload("Tenant")

	return database.PaginateQuery[IdentityProvider](query, filter.Page, filter.Limit)
}

func (r *identityProviderRepository) FindByTenantAndProvider(ctx context.Context, tenantID int64, provider string) (*IdentityProvider, error) {
	var idp IdentityProvider
	err := r.Conn(ctx).
		Where("provider = ? AND deleted_at IS NULL", provider).Scopes(database.TenantScope(tenantID)).
		First(&idp).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &idp, nil
}

func (r *identityProviderRepository) FindAllByTenantID(ctx context.Context, tenantID int64) ([]IdentityProvider, error) {
	var idps []IdentityProvider
	err := r.Conn(ctx).
		Where("deleted_at IS NULL").Scopes(database.TenantScope(tenantID)).
		Find(&idps).Error
	return idps, err
}

func (r *identityProviderRepository) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return database.CountByStatus(r.Conn(ctx).Model(&IdentityProvider{}).Scopes(database.TenantScope(tenantID)), "status", status)
}
