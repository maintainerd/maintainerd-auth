package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type idpTenantRepo struct {
	*database.BaseRepository[idp.Tenant]
}

func newIDPTenantRepo(db *gorm.DB) idp.TenantRepository {
	return &idpTenantRepo{database.NewBaseRepository[idp.Tenant](db, "tenant_uuid", "tenant_id")}
}

func (r *idpTenantRepo) WithTx(tx *gorm.DB) idp.TenantRepository {
	return &idpTenantRepo{r.BaseRepository.WithTx(tx)}
}

type idpUserRepo struct {
	*database.BaseRepository[idp.User]
}

func newIDPUserRepo(db *gorm.DB) idp.UserRepository {
	return &idpUserRepo{database.NewBaseRepository[idp.User](db, "user_uuid", "user_id")}
}

func (r *idpUserRepo) WithTx(tx *gorm.DB) idp.UserRepository {
	return &idpUserRepo{r.BaseRepository.WithTx(tx)}
}

func (r *idpUserRepo) FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*idp.User, error) {
	var u idp.User
	// Same scope as uq_users_tenant_username.
	if err := r.DB().Where("lower(username) = lower(?) AND tenant_id = ? AND deleted_at IS NULL", username, tenantID).First(&u).Error; err != nil {
		return nil, firstOrNil(err)
	}
	return &u, nil
}

func (r *idpUserRepo) FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*idp.User, error) {
	// An empty email means "no email"; it must never match another user (DAT-007).
	if email == "" {
		return nil, nil
	}
	var u idp.User
	err := r.DB().Joins("JOIN user_identities ON user_identities.user_id = users.user_id").
		Where("lower(users.email) = lower(?) AND user_identities.tenant_id = ?", email, tenantID).
		First(&u).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &u, nil
}

type idpUserIdentityRepo struct {
	*database.BaseRepository[idp.UserIdentity]
}

func newIDPUserIdentityRepo(db *gorm.DB) idp.UserIdentityRepository {
	return &idpUserIdentityRepo{database.NewBaseRepository[idp.UserIdentity](db, "user_identity_uuid", "user_identity_id")}
}

func (r *idpUserIdentityRepo) WithTx(tx *gorm.DB) idp.UserIdentityRepository {
	return &idpUserIdentityRepo{r.BaseRepository.WithTx(tx)}
}

func (r *idpUserIdentityRepo) FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*idp.UserIdentity, error) {
	var identity idp.UserIdentity
	if err := clientReachableIdentityQuery(r.DB(), userID, clientID).First(&identity).Error; err != nil {
		return nil, firstOrNil(err)
	}
	return &identity, nil
}

// idpTokenAudienceResolver gives the federation token builder the OAuth token
// endpoint's audience and permissions rules (idp cannot import oauth).
type idpTokenAudienceResolver struct{ db *gorm.DB }

func (a idpTokenAudienceResolver) ResolveAudience(tenantID, clientID int64, audience, resource string) (string, error) {
	return oauth.ResolveClientAudience(a.db, tenantID, clientID, audience, resource)
}

func (a idpTokenAudienceResolver) PermissionNames(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error) {
	return oauth.PermissionNamesForAudience(ctx, a.db, userID, tenantID, clientID, apiAudience)
}

func (r *idpUserIdentityRepo) FindByUserID(ctx context.Context, userID int64) ([]idp.UserIdentity, error) {
	var identities []idp.UserIdentity
	err := r.DB().Where("user_id = ?", userID).Find(&identities).Error
	return identities, err
}

func (r *idpUserIdentityRepo) FindByIdentityProviderAndSub(ctx context.Context, tenantID, identityProviderID int64, sub string) (*idp.UserIdentity, error) {
	var identity idp.UserIdentity
	err := r.DB().Where("tenant_id = ? AND identity_provider_id = ? AND sub = ?", tenantID, identityProviderID, sub).First(&identity).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &identity, nil
}

func (r *idpUserIdentityRepo) CreateByTenantProviderSubIfAbsent(ctx context.Context, identity *idp.UserIdentity) (*idp.UserIdentity, bool, error) {
	if identity.UserIdentityUUID == uuid.Nil {
		identity.UserIdentityUUID = uuid.New()
	}
	// The conflict target MUST name the actual unique index — Postgres resolves
	// the arbiter at plan time, so a stale target fails every insert, not just
	// the conflicting ones. Migration 030 keys uniqueness on (tenant_id, sub):
	// the tenant is the OIDC issuer and `sub` is unique per issuer.
	result := r.DB().Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "tenant_id"},
			{Name: "sub"},
		},
		DoNothing: true,
	}).Create(identity)
	if result.Error != nil {
		return nil, false, result.Error
	}
	if result.RowsAffected > 0 {
		return identity, true, nil
	}
	// Re-read on the SAME key the conflict fired on. Looking it up by
	// (identity provider, sub) would miss a row holding this sub under a
	// different provider — the caller would then see no owner, conclude nothing
	// was wrong, and continue with a user that has no external identity.
	existing, err := r.FindByTenantAndSub(ctx, identity.TenantID, identity.Sub)
	return existing, false, err
}

// FindByTenantAndSub resolves whoever owns a subject within a tenant,
// regardless of which provider issued it. This is the uniqueness key.
func (r *idpUserIdentityRepo) FindByTenantAndSub(ctx context.Context, tenantID int64, sub string) (*idp.UserIdentity, error) {
	var identity idp.UserIdentity
	err := r.DB().Where("tenant_id = ? AND sub = ?", tenantID, sub).First(&identity).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &identity, nil
}

func (r *idpUserIdentityRepo) FindByUserIDAndProvider(ctx context.Context, userID int64, provider string) (*idp.UserIdentity, error) {
	var identity idp.UserIdentity
	err := r.DB().Where("user_id = ? AND provider = ?", userID, provider).First(&identity).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &identity, nil
}

func (r *idpUserIdentityRepo) FindByUserIDAndIdentityProviderID(ctx context.Context, userID int64, idpID int64) (*idp.UserIdentity, error) {
	var identity idp.UserIdentity
	err := r.DB().Where("user_id = ? AND identity_provider_id = ?", userID, idpID).First(&identity).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &identity, nil
}

func (r *idpUserIdentityRepo) DeleteByUserID(ctx context.Context, userID int64) error {
	return r.DB().Where("user_id = ?", userID).Delete(&idp.UserIdentity{}).Error
}

type idpClientRepo struct {
	*database.BaseRepository[idp.Client]
}

func newIDPClientRepo(db *gorm.DB) idp.ClientRepository {
	return &idpClientRepo{database.NewBaseRepository[idp.Client](db, "client_uuid", "client_id")}
}

func (r *idpClientRepo) WithTx(tx *gorm.DB) idp.ClientRepository {
	return &idpClientRepo{r.BaseRepository.WithTx(tx)}
}

func (r *idpClientRepo) FindRedirectURIs(ctx context.Context, clientID int64) ([]idp.ClientURI, error) {
	var uris []idp.ClientURI
	err := r.DB().Where("client_id = ?", clientID).Find(&uris).Error
	if err != nil {
		return nil, err
	}
	return uris, nil
}

func (r *idpClientRepo) FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*idp.Client, error) {
	query := r.DB().Model(&idp.Client{}).
		Where("clients.identifier = ?", clientID).
		// Same gates as client.clientRepository.FindByClientIDAndIdentityProvider.
		// This adapter backs the federated login path, so leaving them off meant a
		// disabled connection or a deactivated provider still minted tokens — the
		// later reachability checks only bite on subsequent API calls, by which
		// point a full-TTL access token has already been issued.
		Where("clients.status = ? AND clients.deleted_at IS NULL", shared.StatusActive)
	if identityProviderIdentifier != "" {
		query = query.
			Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
			Joins("JOIN identity_providers ON identity_providers.identity_provider_id = client_identity_providers.identity_provider_id").
			Where("identity_providers.identifier = ?", identityProviderIdentifier).
			Where("identity_providers.status = ? AND identity_providers.deleted_at IS NULL", shared.StatusActive).
			Where("client_identity_providers.enabled = TRUE AND client_identity_providers.deleted_at IS NULL")
	}
	var c idp.Client
	err := query.First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func (r *idpClientRepo) FindTokenExchangeGrant(ctx context.Context, clientID, identityProviderIdentifier string) (*idp.TokenExchangeGrant, error) {
	var g idp.TokenExchangeGrant
	err := r.DB().Table("clients").
		Select("client_identity_providers.allow_token_exchange, clients.token_endpoint_auth_method, clients.secret_hash, clients.previous_secret_hash, clients.previous_secret_expires_at").
		Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
		Joins("JOIN identity_providers ON identity_providers.identity_provider_id = client_identity_providers.identity_provider_id").
		Where("clients.identifier = ? AND clients.status = ? AND clients.deleted_at IS NULL", clientID, shared.StatusActive).
		Where("identity_providers.identifier = ? AND identity_providers.deleted_at IS NULL", identityProviderIdentifier).
		Where("client_identity_providers.enabled = TRUE AND client_identity_providers.deleted_at IS NULL").
		Take(&g).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &g, nil
}

type idpUserRoleRepo struct {
	*database.BaseRepository[idp.UserRole]
}

func newIDPUserRoleRepo(db *gorm.DB) idp.UserRoleRepository {
	return &idpUserRoleRepo{database.NewBaseRepository[idp.UserRole](db, "", "user_role_id")}
}

func (r *idpUserRoleRepo) WithTx(tx *gorm.DB) idp.UserRoleRepository {
	return &idpUserRoleRepo{r.BaseRepository.WithTx(tx)}
}

func (r *idpUserRoleRepo) FindByUserID(ctx context.Context, userID int64) ([]idp.UserRole, error) {
	var roles []idp.UserRole
	err := r.DB().Where("user_id = ?", userID).Find(&roles).Error
	return roles, err
}

func (r *idpUserRoleRepo) FindByUserIDAndRoleID(ctx context.Context, userID, roleID int64) (*idp.UserRole, error) {
	var role idp.UserRole
	err := r.DB().Where("user_id = ? AND role_id = ?", userID, roleID).First(&role).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &role, nil
}

func (r *idpUserRoleRepo) DeleteByUserIDAndRoleID(ctx context.Context, userID, roleID int64) error {
	return r.DB().Where("user_id = ? AND role_id = ?", userID, roleID).Delete(&idp.UserRole{}).Error
}

type idpRoleRepo struct {
	*database.BaseRepository[idp.Role]
}

func newIDPRoleRepo(db *gorm.DB) idp.RoleRepository {
	return &idpRoleRepo{database.NewBaseRepository[idp.Role](db, "role_uuid", "role_id")}
}

func (r *idpRoleRepo) WithTx(tx *gorm.DB) idp.RoleRepository {
	return &idpRoleRepo{r.BaseRepository.WithTx(tx)}
}

func (r *idpRoleRepo) FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*idp.Role, error) {
	var role idp.Role
	err := r.DB().Where("name = ? AND tenant_id = ?", name, tenantID).First(&role).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &role, nil
}

func (r *idpRoleRepo) FindPaginated(ctx context.Context, filter idp.RoleRepositoryGetFilter) (*idp.PaginationResult[idp.Role], error) {
	conditions := map[string]any{"tenant_id": filter.TenantID}
	if filter.Name != nil {
		conditions["name"] = *filter.Name
	}
	if filter.Status != nil {
		conditions["status"] = *filter.Status
	}
	if filter.IsDefault != nil {
		conditions["is_default"] = *filter.IsDefault
	}
	if filter.IsSystem != nil {
		conditions["is_system"] = *filter.IsSystem
	}
	return r.Paginate(ctx, conditions, filter.Page, filter.Limit)
}

// idpRegistrationFlowInviteCounter answers idp's read-only question "is this
// registration flow still referenced by a pending invite". Invites belong to the
// invite domain, so idp reaches them through this narrow port rather than
// querying the table directly from its service layer.
type idpRegistrationFlowInviteCounter struct {
	db *gorm.DB
}

func newIDPRegistrationFlowInviteCounter(db *gorm.DB) idp.RegistrationFlowInviteCounter {
	return &idpRegistrationFlowInviteCounter{db: db}
}

func (c *idpRegistrationFlowInviteCounter) WithTx(tx *gorm.DB) idp.RegistrationFlowInviteCounter {
	return &idpRegistrationFlowInviteCounter{db: tx}
}

func (c *idpRegistrationFlowInviteCounter) CountPendingByRegistrationFlowID(registrationFlowID int64) (int64, error) {
	var count int64
	err := c.db.
		Table("invites").
		Where("registration_flow_id = ? AND status = ? AND deleted_at IS NULL", registrationFlowID, "pending").
		Count(&count).Error
	return count, err
}

// idpRolePermissionNameReader lists a role's permission names so idp can apply
// the grantable-role cap on registration flows. Permissions belong to iam, so
// idp reaches them through this narrow read-only port.
type idpRolePermissionNameReader struct {
	db *gorm.DB
}

func newIDPRolePermissionNameReader(db *gorm.DB) idp.RolePermissionNameReader {
	return &idpRolePermissionNameReader{db: db}
}

func (r *idpRolePermissionNameReader) WithTx(tx *gorm.DB) idp.RolePermissionNameReader {
	return &idpRolePermissionNameReader{db: tx}
}

func (r *idpRolePermissionNameReader) FindPermissionNamesByRoleID(roleID int64) ([]string, error) {
	var names []string
	err := r.db.
		Table("role_permissions").
		Joins("JOIN permissions ON permissions.permission_id = role_permissions.permission_id").
		Where("role_permissions.role_id = ? AND permissions.deleted_at IS NULL", roleID).
		Pluck("permissions.name", &names).Error
	return names, err
}
