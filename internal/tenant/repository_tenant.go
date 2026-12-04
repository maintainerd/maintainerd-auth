package tenant

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

type TenantRepositoryGetFilter struct {
	Name        *string
	DisplayName *string
	Description *string
	Status      []string
	IsSystem    *bool
	// TenantIDs, when non-empty, restricts results to these tenant IDs.
	TenantIDs []int64
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type TenantRepository interface {
	BaseRepositoryMethods[Tenant]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Tenant, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*Tenant, error)
	FindAll(ctx context.Context, preloads ...string) ([]Tenant, error)
	// AnyExists reports whether any live tenant exists without loading rows.
	AnyExists(ctx context.Context) (bool, error)
	DeleteByUUID(ctx context.Context, uuid any) error
	WithTx(tx *gorm.DB) TenantRepository
	FindByName(ctx context.Context, name string) (*Tenant, error)
	FindSystem(ctx context.Context) (*Tenant, error)
	FindPaginated(ctx context.Context, filter TenantRepositoryGetFilter) (*PaginationResult[Tenant], error)
	SetStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status string) error
	// UpdateByID writes only the given columns (DAT-013).
	UpdateByID(ctx context.Context, id any, updatedData any) (*Tenant, error)
	DeleteCascade(ctx context.Context, tx *gorm.DB, tenantID int64, cascadeModels []any) error
	// PolicyReferencesSlug reports whether any live policy names slug as the
	// tenant segment of an MRN resource (IAM-015).
	PolicyReferencesSlug(ctx context.Context, slug string) (bool, error)
	// ReleaseSlug records that tenantID gave up slug by a rename or a delete
	// (MTN-018).
	ReleaseSlug(ctx context.Context, slug string, tenantID int64) error
	// SlugReservedForOther reports whether another tenant than tenantID (0 for
	// a new tenant) released slug after since.
	SlugReservedForOther(ctx context.Context, slug string, tenantID int64, since time.Time) (bool, error)
}

type tenantRepository struct {
	*BaseRepository[Tenant]
}

func (r *tenantRepository) PolicyReferencesSlug(ctx context.Context, slug string) (bool, error) {
	// An MRN tenant segment sits after "mrn:<service>:"; service segments are
	// [a-z0-9-] or "*", and a slug is [a-z0-9-], so it needs no escaping.
	var n int64
	err := r.DB().WithContext(ctx).Table("policies").
		Where("deleted_at IS NULL AND document::text ~ ?", "mrn:[a-z0-9*-]*:"+slug+":").
		Count(&n).Error
	return n > 0, err
}

func (r *tenantRepository) ReleaseSlug(ctx context.Context, slug string, tenantID int64) error {
	return r.DB().WithContext(ctx).Exec(`INSERT INTO tenant_slug_history (slug, tenant_id) VALUES (?, ?)`, slug, tenantID).Error
}

func (r *tenantRepository) SlugReservedForOther(ctx context.Context, slug string, tenantID int64, since time.Time) (bool, error) {
	var n int64
	err := r.DB().WithContext(ctx).Table("tenant_slug_history").
		Where("slug = ? AND tenant_id <> ? AND released_at > ?", slug, tenantID, since).
		Count(&n).Error
	return n > 0, err
}

func NewTenantRepository(db *gorm.DB) TenantRepository {
	return &tenantRepository{
		BaseRepository: database.NewBaseRepository[Tenant](db, "tenant_uuid", "tenant_id"),
	}
}

func (r *tenantRepository) WithTx(tx *gorm.DB) TenantRepository {
	return &tenantRepository{
		BaseRepository: r.BaseRepository.WithTx(tx),
	}
}

func (r *tenantRepository) FindByName(ctx context.Context, name string) (*Tenant, error) {
	var tenant Tenant
	err := r.DB().WithContext(ctx).Where("name = ?", name).First(&tenant).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &tenant, nil
}

func (r *tenantRepository) AnyExists(ctx context.Context) (bool, error) {
	var exists bool
	err := r.DB().WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM tenants WHERE deleted_at IS NULL)`).Scan(&exists).Error
	return exists, err
}

// FindSystem returns the unique system tenant (is_system = true).
// There is always exactly one system tenant; it cannot be deleted.
func (r *tenantRepository) FindSystem(ctx context.Context) (*Tenant, error) {
	var tenant Tenant
	err := r.DB().WithContext(ctx).Where("is_system = ?", true).First(&tenant).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &tenant, nil
}

func (r *tenantRepository) FindPaginated(ctx context.Context, filter TenantRepositoryGetFilter) (*PaginationResult[Tenant], error) {
	query := r.DB().WithContext(ctx).Model(&Tenant{})

	query = database.ApplyILike(query, "name", filter.Name)
	query = database.ApplyILike(query, "display_name", filter.DisplayName)
	query = database.ApplyILike(query, "description", filter.Description)
	if len(filter.Status) > 0 {
		query = query.Where("status IN ?", filter.Status)
	}
	if filter.IsSystem != nil {
		query = query.Where("is_system = ?", *filter.IsSystem)
	}
	if len(filter.TenantIDs) > 0 {
		query = query.Where("tenant_id IN ?", filter.TenantIDs)
	}

	query = query.Order(database.SanitizeOrder(filter.SortBy, filter.SortOrder, "created_at DESC"))

	return database.PaginateQuery[Tenant](query, filter.Page, filter.Limit)
}

func (r *tenantRepository) SetStatusByUUID(ctx context.Context, tenantUUID uuid.UUID, status string) error {
	return r.DB().WithContext(ctx).Model(&Tenant{}).Where("tenant_uuid = ?", tenantUUID).Update("status", status).Error
}

func (r *tenantRepository) DeleteCascade(ctx context.Context, tx *gorm.DB, tenantID int64, cascadeModels []any) error {
	if err := tx.WithContext(ctx).Exec("SELECT set_config('maintainerd.allow_auth_event_delete', ?, true)", "tenant_delete").Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Exec(
		"DELETE FROM webhook_endpoint_events WHERE webhook_endpoint_id IN (SELECT webhook_endpoint_id FROM webhook_endpoints WHERE tenant_id = ?)",
		tenantID,
	).Error; err != nil {
		return err
	}
	for _, m := range cascadeModels {
		if err := tx.WithContext(ctx).Scopes(database.TenantScope(tenantID)).Delete(m).Error; err != nil {
			return err
		}
	}
	return nil
}

// revokeTenantSessions ends every live user session and OAuth refresh token of
// a tenant. Session-bound access tokens are checked against user_sessions on
// every request, so they stop working at once; without this a suspended
// tenant's users stayed signed in until their tokens expired (TEN-010).
func revokeTenantSessions(db *gorm.DB, tenantID int64) error {
	if err := db.Exec(`UPDATE user_sessions SET revoked_at = now(), revoked_reason = ? WHERE tenant_id = ? AND revoked_at IS NULL`,
		shared.SessionRevokeAdmin, tenantID).Error; err != nil {
		return err
	}
	return db.Exec(`UPDATE oauth_refresh_tokens SET is_revoked = TRUE, revoked_at = now() WHERE tenant_id = ? AND is_revoked = FALSE`,
		tenantID).Error
}

// deactivateTenantUsers ends every account of a deleted tenant at once rather
// than at the purge: users are set inactive and every session and refresh
// token is revoked (MTN-008).
func deactivateTenantUsers(db *gorm.DB, tenantID int64) error {
	if err := db.Exec(`UPDATE users SET status = ? WHERE tenant_id = ? AND status <> ?`,
		shared.StatusInactive, tenantID, shared.StatusInactive).Error; err != nil {
		return err
	}
	return revokeTenantSessions(db, tenantID)
}

// deactivateRemovedMember ends a removed member's access to the tenant: their
// tenant-local account (the copy made when they were added) is set inactive and
// its sessions and OAuth refresh tokens are revoked. Deleting only the
// membership row left that account able to sign in (TEN-019).
func deactivateRemovedMember(db *gorm.DB, tenantID, userID int64) error {
	if err := db.Exec(`UPDATE users SET status = ? WHERE tenant_id = ? AND user_id = ?`,
		shared.StatusInactive, tenantID, userID).Error; err != nil {
		return err
	}
	if err := db.Exec(`UPDATE user_sessions SET revoked_at = now(), revoked_reason = ? WHERE tenant_id = ? AND user_id = ? AND revoked_at IS NULL`,
		shared.SessionRevokeAdmin, tenantID, userID).Error; err != nil {
		return err
	}
	return db.Exec(`UPDATE oauth_refresh_tokens SET is_revoked = TRUE, revoked_at = now() WHERE tenant_id = ? AND user_id = ? AND is_revoked = FALSE`,
		tenantID, userID).Error
}

// retargetSystemClientHosts moves a renamed tenant's system clients (console,
// identity) from the old slug's hosted hosts to the new one. The seeder copies
// those hosts into client_uris and clients.domain at creation, so without this a
// rename leaves the console and hosted login redirecting to the old subdomain
// (TEN-005). Only rows equal to, or under, the old derived host are rewritten.
func retargetSystemClientHosts(db *gorm.DB, tenantID int64, oldName, newName string) error {
	for _, surface := range []string{shared.FrontendSurfaceConsole, shared.FrontendSurfaceIdentity} {
		oldHost := shared.FrontendURL(surface, oldName, false, "")
		newHost := shared.FrontendURL(surface, newName, false, "")
		if err := db.Exec(`UPDATE client_uris SET uri = ? || substr(uri, ?)
WHERE tenant_id = ? AND (uri = ? OR uri LIKE ?)
AND client_id IN (SELECT client_id FROM clients WHERE tenant_id = ? AND is_system = TRUE)`,
			newHost, len(oldHost)+1, tenantID, oldHost, oldHost+"/%", tenantID).Error; err != nil {
			return err
		}
		if err := db.Exec(`UPDATE clients SET domain = ? WHERE tenant_id = ? AND is_system = TRUE AND domain = ?`,
			newHost, tenantID, oldHost).Error; err != nil {
			return err
		}
	}
	return nil
}
