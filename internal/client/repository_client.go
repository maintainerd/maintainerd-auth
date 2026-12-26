package client

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// clientSortColumns is this table's own sort allowlist. The global set in
// platform/database is a union across every table, so it contains columns
// `clients` does not have — email, username, first_name, event_type, type and
// others. Ordering by one of those reached Postgres as an undefined column and
// surfaced as a 500 rather than a 400.
var clientSortColumns = map[string]struct{}{
	"created_at": {}, "updated_at": {}, "name": {}, "display_name": {},
	"client_type": {}, "status": {}, "identifier": {}, "domain": {},
	"is_default": {}, "is_system": {}, "tenant_id": {},
}

type ClientRepositoryGetFilter struct {
	Search             *string
	TenantID           int64
	Name               *string
	DisplayName        *string
	ClientType         []string
	Status             []string
	IsDefault          *bool
	IsSystem           *bool
	RegisteredVia      *string
	IdentityProviderID *int64
	Page               int
	Limit              int
	SortBy             string
	SortOrder          string
}

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Client, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]Client, error)
	FindAll(ctx context.Context, preloads ...string) ([]Client, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*Client, error)
	UpdateByUUID(ctx context.Context, uuid any, updatedData any) (*Client, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*Client, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	DeleteByID(ctx context.Context, id any) error
	Paginate(ctx context.Context, conditions map[string]any, page int, limit int, preloads ...string) (*PaginationResult[Client], error)
	FindByUUIDAndTenantID(ctx context.Context, clientUUID uuid.UUID, tenantID int64) (*Client, error)
	// FindByUUIDAndTenantIDForUpdate is FindByUUIDAndTenantID holding the row
	// lock (SELECT ... FOR UPDATE) for the rest of the transaction.
	FindByUUIDAndTenantIDForUpdate(ctx context.Context, clientUUID uuid.UUID, tenantID int64) (*Client, error)
	FindByNameAndIdentityProvider(ctx context.Context, name string, identityProviderID int64, tenantID int64) (*Client, error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Client, error)
	FindByClientID(ctx context.Context, clientID string, tenantID int64) (*Client, error)
	FindByIdentifier(ctx context.Context, identifier string) (*Client, error)
	ExistsByIdentifier(ctx context.Context, identifier string) (bool, error)
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]Client, error)
	// FindByIDsAndTenantID returns the tenant's live clients among ids, with no
	// relations; an id that does not resolve is absent.
	FindByIDsAndTenantID(ctx context.Context, ids []int64, tenantID int64) ([]Client, error)
	FindSystem(ctx context.Context) (*Client, error)
	FindSystemByTenantIdentifier(ctx context.Context, tenantIdentifier string) (*Client, error)
	FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*Client, error)
	// FindActiveSystemByTenantIDAndName returns the tenant's active system
	// client called name, without preloads.
	FindActiveSystemByTenantIDAndName(ctx context.Context, tenantID int64, name string) (*Client, error)
	FindDefaultByTenantID(ctx context.Context, tenantID int64) (*Client, error)
	FindPaginated(ctx context.Context, filter ClientRepositoryGetFilter) (*PaginationResult[Client], error)
	SetStatusByUUID(ctx context.Context, clientUUID uuid.UUID, tenantID int64, status string) error
	FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*Client, error)
	DeleteByUUIDAndTenantID(ctx context.Context, clientUUID uuid.UUID, tenantID int64) error
	// CountByStatus counts the tenant's live clients; status "" counts them all.
	CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error)
}

type clientRepository struct {
	*BaseRepository[Client]
}

func NewClientRepository(db *gorm.DB) ClientRepository {
	return &clientRepository{
		BaseRepository: database.NewBaseRepository[Client](db, "client_uuid", "client_id"),
	}
}

func (r *clientRepository) FindByUUIDAndTenantID(ctx context.Context, clientUUID uuid.UUID, tenantID int64) (*Client, error) {
	return r.findByUUIDAndTenantID(r.Conn(ctx), clientUUID, tenantID)
}

// FindByUUIDAndTenantIDForUpdate locks the client row, so read-modify-write
// mutations (Update, RotateSecret, SetStatus) serialize: the optimistic
// updated_at check cannot pass twice, and a whole-row Save cannot write back a
// secret a concurrent rotation just replaced (TEN-015).
func (r *clientRepository) FindByUUIDAndTenantIDForUpdate(ctx context.Context, clientUUID uuid.UUID, tenantID int64) (*Client, error) {
	return r.findByUUIDAndTenantID(r.Conn(ctx).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: clause.CurrentTable}}), clientUUID, tenantID)
}

func (r *clientRepository) findByUUIDAndTenantID(db *gorm.DB, clientUUID uuid.UUID, tenantID int64) (*Client, error) {
	var client Client
	err := db.
		Preload("Tenant").
		Preload("Branding").
		Preload("ConnectedProviders.IdentityProvider").
		Preload("ClientURIs").
		Where("client_uuid = ?", clientUUID).Scopes(database.TenantScope(tenantID)).
		First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &client, nil
}

func (r *clientRepository) FindByNameAndIdentityProvider(ctx context.Context, name string, identityProviderID int64, tenantID int64) (*Client, error) {
	var client Client
	query := r.Conn(ctx).Where("clients.name = ?", name).Scopes(database.TenantScopeOn("clients", tenantID))
	if identityProviderID > 0 {
		query = query.
			Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
			Where("client_identity_providers.identity_provider_id = ? AND client_identity_providers.deleted_at IS NULL", identityProviderID)
	}
	err := query.First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &client, nil
}

// FindByIdentifier returns the active client with the given globally-unique
// identifier string, preloading its tenant and enabled provider connections.
func (r *clientRepository) FindByIdentifier(ctx context.Context, identifier string) (*Client, error) {
	var client Client
	err := r.Conn(ctx).
		Where("identifier = ? AND status = ?", identifier, shared.StatusActive).
		Preload("Tenant").
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		First(&client).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

// ExistsByIdentifier reports whether any client already holds this OAuth
// client_id. Deliberately unscoped and status-agnostic: FindByIdentifier filters
// to active rows, which is the wrong question when allocating a new identifier —
// an inactive or soft-deleted client still owns the value, and reusing it would
// re-point anything still holding the old client_id at a different client.
func (r *clientRepository) ExistsByIdentifier(ctx context.Context, identifier string) (bool, error) {
	var count int64
	err := r.Conn(ctx).Unscoped().
		Model(&Client{}).
		Where("identifier = ?", identifier).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *clientRepository) FindByClientID(ctx context.Context, clientID string, tenantID int64) (*Client, error) {
	var client Client
	err := r.Conn(ctx).Where("client_id = ?", clientID).Scopes(database.TenantScope(tenantID)).First(&client).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

func (r *clientRepository) FindByIDsAndTenantID(ctx context.Context, ids []int64, tenantID int64) ([]Client, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var clients []Client
	err := r.Conn(ctx).Where("client_id IN ?", ids).Scopes(database.TenantScope(tenantID)).Find(&clients).Error
	return clients, err
}

func (r *clientRepository) FindAllByTenantID(ctx context.Context, tenantID int64) ([]Client, error) {
	var clients []Client
	err := r.Conn(ctx).
		Scopes(database.TenantScopeOn("clients", tenantID)).
		Find(&clients).Error
	return clients, err
}

// FindSystem returns the active system client belonging to the system tenant
// (is_system = true on both tenant and client). The seeded system client is the
// auth-console SPA used to bootstrap the management surface on port 8080.
func (r *clientRepository) FindSystem(ctx context.Context) (*Client, error) {
	var client Client
	err := r.Conn(ctx).
		Joins("JOIN tenants ON tenants.tenant_id = clients.tenant_id").
		Where("clients.is_system = ? AND clients.status = ?", true, shared.StatusActive).
		Where("clients.name = ?", shared.SystemClientNameAuthConsole).
		Where("tenants.is_system = ?", true).
		Preload("Tenant").
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		Preload("ConnectedProviders.IdentityProvider.Tenant").
		First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

// FindSystemByTenantIdentifier returns the active is_system client belonging
// to the tenant identified by its name (the DNS slug). This is used when the
// API consumer provides a tenant_id (tenant name) instead of a client_id.
func (r *clientRepository) FindSystemByTenantIdentifier(ctx context.Context, tenantIdentifier string) (*Client, error) {
	return r.FindSystemByTenantIdentifierAndName(ctx, tenantIdentifier, shared.SystemClientNameAuthConsole)
}

// FindSystemByTenantIdentifierAndName returns the named active is_system client
// belonging to the tenant identified by its name (the DNS slug). The
// tenantIdentifier argument now carries the tenant name.
func (r *clientRepository) FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*Client, error) {
	var client Client
	err := r.Conn(ctx).
		Joins("JOIN tenants ON tenants.tenant_id = clients.tenant_id").
		Where("clients.is_system = ? AND clients.status = ?", true, shared.StatusActive).
		Where("clients.name = ?", name).
		Where("tenants.name = ?", tenantIdentifier).
		Preload("Tenant").
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		Preload("ConnectedProviders.IdentityProvider.Tenant").
		First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

// FindByNameAndTenantID returns the client with the given name within the
// tenant, regardless of which identity provider it is attached to.
func (r *clientRepository) FindActiveSystemByTenantIDAndName(ctx context.Context, tenantID int64, name string) (*Client, error) {
	var client Client
	err := r.Conn(ctx).
		Where("is_system = ? AND status = ? AND name = ?", true, shared.StatusActive, name).
		Scopes(database.TenantScope(tenantID)).
		First(&client).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

func (r *clientRepository) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Client, error) {
	var client Client
	err := r.Conn(ctx).
		Where("LOWER(name) = LOWER(?)", name).Scopes(database.TenantScope(tenantID)).
		Preload("Tenant").
		// Callers create user identities against this client, and an identity
		// names its provider (migration 030). Without these preloads the
		// connection is invisible and every such caller fails closed.
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

func (r *clientRepository) FindDefaultByTenantID(ctx context.Context, tenantID int64) (*Client, error) {
	var client Client
	err := r.Conn(ctx).
		Where("is_default = true AND status = ?", shared.StatusActive).Scopes(database.TenantScope(tenantID)).
		Preload("Tenant").
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		Preload("ConnectedProviders.IdentityProvider.Tenant").
		First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &client, nil
}

func (r *clientRepository) FindPaginated(ctx context.Context, filter ClientRepositoryGetFilter) (*PaginationResult[Client], error) {
	query := r.Conn(ctx).Model(&Client{}).Scopes(database.TenantScopeOn("clients", filter.TenantID))

	// Filters with LIKE
	query = database.ApplySearch(query, filter.Search, "clients.name", "clients.display_name")
	query = database.ApplyILike(query, "clients.name", filter.Name)
	query = database.ApplyILike(query, "clients.display_name", filter.DisplayName)

	// Filters with exact match
	if len(filter.Status) > 0 {
		query = query.Where("clients.status IN ?", filter.Status)
	}
	if filter.IsDefault != nil {
		query = query.Where("clients.is_default = ?", *filter.IsDefault)
	}
	if filter.IsSystem != nil {
		query = query.Where("clients.is_system = ?", *filter.IsSystem)
	}
	if filter.RegisteredVia != nil {
		query = query.Where("clients.registered_via = ?", *filter.RegisteredVia)
	}
	if len(filter.ClientType) > 0 {
		query = query.Where("clients.client_type IN ?", filter.ClientType)
	}
	if filter.IdentityProviderID != nil {
		query = query.
			Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
			Where("client_identity_providers.identity_provider_id = ? AND client_identity_providers.deleted_at IS NULL", *filter.IdentityProviderID)
	}

	// Sorting — protected against SQL injection via allowlist
	query = query.Order(database.SanitizeOrderInPrefixed(clientSortColumns, "clients.", filter.SortBy, filter.SortOrder, "clients.created_at DESC")).
		Preload("Tenant").
		Preload("Branding").
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		Preload("ClientURIs")

	return database.PaginateQuery[Client](query, filter.Page, filter.Limit)
}

func (r *clientRepository) SetStatusByUUID(ctx context.Context, clientUUID uuid.UUID, tenantID int64, status string) error {
	return r.Conn(ctx).Model(&Client{}).
		Where("client_uuid = ?", clientUUID).Scopes(database.TenantScope(tenantID)).
		Update("status", status).Error
}

func (r *clientRepository) FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*Client, error) {
	var client Client

	query := r.Conn(ctx).
		Where("clients.identifier = ?", clientID).
		Where("clients.status = ?", shared.StatusActive).
		Preload("Tenant").
		Preload("ConnectedProviders", "enabled = ?", true).
		Preload("ConnectedProviders.IdentityProvider").
		Preload("ConnectedProviders.IdentityProvider.Tenant")
	if identityProviderIdentifier != "" {
		query = query.
			Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
			Joins("JOIN identity_providers ON identity_providers.identity_provider_id = client_identity_providers.identity_provider_id").
			Where("identity_providers.identifier = ?", identityProviderIdentifier).
			Where("identity_providers.status = ? AND client_identity_providers.enabled = ? AND client_identity_providers.deleted_at IS NULL", shared.StatusActive, true)
	}

	err := query.First(&client).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &client, nil
}

func (r *clientRepository) DeleteByUUIDAndTenantID(ctx context.Context, clientUUID uuid.UUID, tenantID int64) error {
	result := r.Conn(ctx).Where("client_uuid = ?", clientUUID).Scopes(database.TenantScope(tenantID)).Delete(&Client{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return apperror.ErrGone
	}
	return nil
}

func (r *clientRepository) CountByStatus(ctx context.Context, tenantID int64, status string) (int64, error) {
	return database.CountByStatus(r.Conn(ctx).Model(&Client{}).Scopes(database.TenantScope(tenantID)), "status", status)
}
