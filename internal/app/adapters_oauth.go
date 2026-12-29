package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/server"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"gorm.io/gorm"
)

type oauthClientRepo struct {
	*database.BaseRepository[oauth.Client]
}

func newOAuthClientRepo(db *gorm.DB) oauth.ClientRepository {
	return &oauthClientRepo{database.NewBaseRepository[oauth.Client](db, "client_uuid", "client_id")}
}

func (r *oauthClientRepo) FindSystem(ctx context.Context) (*oauth.Client, error) {
	var c oauth.Client
	err := r.Conn(ctx).Where("is_system = ?", true).First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func (r *oauthClientRepo) FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*oauth.Client, error) {
	query := r.Conn(ctx).Model(&oauth.Client{}).
		Where("clients.identifier = ?", clientID).
		Where("clients.status = ?", shared.StatusActive)
	if identityProviderIdentifier != "" {
		query = query.
			Joins("JOIN client_identity_providers ON client_identity_providers.client_id = clients.client_id").
			Joins("JOIN identity_providers ON identity_providers.identity_provider_id = client_identity_providers.identity_provider_id").
			Where("identity_providers.identifier = ?", identityProviderIdentifier).
			Where("identity_providers.status = ? AND client_identity_providers.enabled = ? AND client_identity_providers.deleted_at IS NULL", shared.StatusActive, true)
	}
	var c oauth.Client
	err := query.
		Preload("Tenant").
		Preload("ClientURIs").
		First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func (r *oauthClientRepo) FindByIdentifier(ctx context.Context, identifier string) (*oauth.Client, error) {
	return r.FindByClientIDAndIdentityProvider(ctx, identifier, "")
}

func (r *oauthClientRepo) FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*oauth.Client, error) {
	var c oauth.Client
	err := r.Conn(ctx).
		Joins("JOIN tenants ON tenants.tenant_id = clients.tenant_id").
		Where("clients.is_system = ? AND clients.status = ?", true, shared.StatusActive).
		Where("clients.name = ?", name).
		// The tenants.identifier COLUMN was dropped — the tenant name IS the
		// slug now. Must mirror client.clientRepository.FindSystemByTenantIdentifierAndName.
		Where("tenants.name = ?", tenantIdentifier).
		Preload("Tenant").
		First(&c).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &c, nil
}

func newOAuthClientURIRepo(db *gorm.DB) oauth.ClientURIRepository {
	return database.NewBaseRepository[oauth.ClientURI](db, "client_uri_uuid", "client_uri_id")
}

type oauthTenantRepo struct {
	*database.BaseRepository[oauth.Tenant]
}

func newOAuthTenantRepo(db *gorm.DB) oauth.TenantRepository {
	return &oauthTenantRepo{database.NewBaseRepository[oauth.Tenant](db, "tenant_uuid", "tenant_id")}
}

func (r *oauthTenantRepo) FindSystem(ctx context.Context) (*oauth.Tenant, error) {
	var t oauth.Tenant
	err := r.Conn(ctx).Where("is_system = ?", true).First(&t).Error
	if err != nil {
		return nil, firstOrNil(err)
	}
	return &t, nil
}

type oauthUserRepo struct {
	*database.BaseRepository[oauth.User]
}

func newOAuthUserRepo(db *gorm.DB) oauth.UserRepository {
	return &oauthUserRepo{database.NewBaseRepository[oauth.User](db, "user_uuid", "user_id")}
}

// FindByID loads a user (with roles + profile) by user_id and
// maps it to the oauth/authctx user shape used for token claims.
//
// The oauth user type (oauth.User = authctx.AuthUser) is a context/DTO struct,
// not a GORM table model — its Roles/Permissions/Profile fields have no DB
// columns or foreign keys, so querying GORM directly into it fails schema
// parsing. These finders therefore query the real `users` table model and map
// the result instead of relying on the embedded BaseRepository.
func (r *oauthUserRepo) FindByID(ctx context.Context, id any, _ ...string) (*oauth.User, error) {
	return r.take(userWithRolesQuery(r.Conn(ctx)).Where("users.user_id = ?", id))
}

func (r *oauthUserRepo) take(query *gorm.DB) (*oauth.User, error) {
	var u user.User
	if err := query.Take(&u).Error; err != nil {
		return nil, firstOrNil(err)
	}
	return mapUserToOAuthUser(&u), nil
}

func (r *oauthUserRepo) FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*oauth.User, error) {
	// An empty email means "no email"; it must never match another user (DAT-007).
	if email == "" {
		return nil, nil
	}
	return r.take(userWithRolesQuery(r.Conn(ctx)).Where("lower(users.email) = lower(?) AND users.tenant_id = ?", email, tenantID)) // unique by uq_users_tenant_email
}

func (r *oauthUserRepo) FindByUUIDAndTenantID(ctx context.Context, userUUID uuid.UUID, tenantID int64) (*oauth.User, error) {
	return r.take(userWithRolesQuery(r.Conn(ctx)).Where("users.user_uuid = ? AND users.tenant_id = ?", userUUID, tenantID))
}

func (r *oauthUserRepo) FindBySubAndClientID(ctx context.Context, sub, clientID string) (*oauth.User, error) {
	return r.take(userWithRolesQuery(r.Conn(ctx)).
		Joins("JOIN user_identities ON user_identities.user_id = users.user_id").
		Joins(`JOIN clients ON clients.identifier = ?
			AND clients.tenant_id = user_identities.tenant_id
			AND clients.status = ?
			AND clients.deleted_at IS NULL`, clientID, shared.StatusActive).
		// Identities belong to a provider, not a client — the client reaches one
		// only through an enabled connection to a live, active provider. Deleting
		// or deactivating the provider must cut access off here too, otherwise
		// revoking a compromised IdP would stop new logins while leaving existing
		// tokens working.
		Joins(`JOIN client_identity_providers cip
			ON cip.client_id = clients.client_id
			AND cip.identity_provider_id = user_identities.identity_provider_id
			AND cip.enabled = TRUE
			AND cip.deleted_at IS NULL`).
		Joins(`JOIN identity_providers idp
			ON idp.identity_provider_id = user_identities.identity_provider_id
			AND idp.deleted_at IS NULL
			AND idp.status = ?`, shared.StatusActive).
		Where("user_identities.sub = ?", sub).
		Order("users.user_id"))
}

// userWithRolesQuery loads what ToAuthUser maps in two statements (DAT-028). No
// role permissions: that claim is resolved per audience (IAM-012).
func userWithRolesQuery(db *gorm.DB) *gorm.DB {
	return db.
		Joins("Profile", db.Session(&gorm.Session{NewDB: true}).Where(&user.Profile{IsDefault: true})).
		Joins("UserSetting").
		Preload("UserRoles", func(tx *gorm.DB) *gorm.DB { return tx.Joins("Role") })
}

// mapUserToOAuthUser maps the persisted user model to the oauth/authctx user
// shape through the auth middleware's own mapping, so token claims and request
// context agree on roles, permissions and profile.
func mapUserToOAuthUser(u *user.User) *oauth.User {
	return server.ToAuthUser(u, 0)
}

// oauthUserIdentityRepo gives oauth the sub of the identity a user presents to
// a client, through the user domain's repository, which owns user_identities.
type oauthUserIdentityRepo struct{ identities user.UserIdentityRepository }

func newOAuthUserIdentityRepo(db *gorm.DB) oauth.UserIdentityRepository {
	return &oauthUserIdentityRepo{identities: user.NewUserIdentityRepository(db)}
}

func (r *oauthUserIdentityRepo) FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*oauth.UserIdentity, error) {
	identity, err := r.identities.FindByUserIDAndClientReachable(ctx, userID, clientID)
	if identity == nil {
		return nil, err
	}
	return &oauth.UserIdentity{Sub: identity.Sub}, nil
}

// clientReachableIdentityQuery mirrors
// user.userIdentityRepository.FindByUserIDAndClientReachable — they MUST agree,
// or a client refused at login could still mint tokens through OAuth or
// federation. Reachability is an enabled connection to a live, active provider;
// ordering is deterministic so `sub` does not move between grants.
func clientReachableIdentityQuery(db *gorm.DB, userID, clientID int64) *gorm.DB {
	return db.
		Joins(`JOIN client_identity_providers cip
			ON cip.identity_provider_id = user_identities.identity_provider_id
			AND cip.tenant_id = user_identities.tenant_id
			AND cip.enabled = TRUE
			AND cip.deleted_at IS NULL`).
		Joins(`JOIN identity_providers idp
			ON idp.identity_provider_id = user_identities.identity_provider_id
			AND idp.deleted_at IS NULL
			AND idp.status = ?`, shared.StatusActive).
		Where("user_identities.user_id = ?", userID).
		Where("cip.client_id = ?", clientID).
		Order("idp.is_system DESC, user_identities.user_identity_id ASC")
}
