package idp

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Tenant struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	Status      string
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Tenant) TableName() string { return "tenants" }

type TenantServiceDataResult struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	Identifier  string
	Status      string
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type UserIdentity struct {
	UserIdentityID     int64 `gorm:"column:user_identity_id;primaryKey"`
	UserIdentityUUID   uuid.UUID
	TenantID           int64
	UserID             int64
	IdentityProviderID int64
	Provider           string
	Sub                string
	Metadata           datatypes.JSON
	JITProvisionedAt   *time.Time
	ProvisioningSource *string
	Tenant             *Tenant           `gorm:"foreignKey:TenantID;references:TenantID"`
	IdentityProvider   *IdentityProvider `gorm:"foreignKey:IdentityProviderID;references:IdentityProviderID"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (UserIdentity) TableName() string { return "user_identities" }

type User struct {
	UserID   int64 `gorm:"column:user_id;primaryKey"`
	UserUUID uuid.UUID
	TenantID int64
	Username string
	Fullname string `gorm:"-"`
	// An upstream with no email is stored as NULL, not '' (nullempty serializer):
	// '' made the second emailless JIT user collide with the first (IDP-013),
	// and chk_users_email_not_blank now rejects it (DAT-007).
	Email           string `gorm:"column:email;serializer:nullempty"`
	Phone           string `gorm:"column:phone;serializer:nullempty"`
	Password        *string
	IsEmailVerified bool
	IsPhoneVerified bool
	Status          string
	Metadata        datatypes.JSON
	UserIdentities  []UserIdentity `gorm:"foreignKey:UserID;references:UserID"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (User) TableName() string { return "users" }

type Client struct {
	ClientID           int64
	ClientUUID         uuid.UUID
	TenantID           int64
	IdentityProviderID int64             `gorm:"-"`
	IdentityProvider   *IdentityProvider `gorm:"-"`
	Name               string
	DisplayName        string
	ClientType         string
	Domain             *string
	Identifier         *string
	Status             string
	IsDefault          bool
	IsSystem           bool
	Tenant             *Tenant `gorm:"foreignKey:TenantID;references:TenantID"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Client) TableName() string { return "clients" }

// TokenExchangeGrant is a client's permission to use /federation/token with
// one provider, plus what it needs to authenticate there (IDP-015).
type TokenExchangeGrant struct {
	AllowTokenExchange      bool       `gorm:"column:allow_token_exchange"`
	TokenEndpointAuthMethod string     `gorm:"column:token_endpoint_auth_method"`
	SecretHash              *string    `gorm:"column:secret_hash"`
	PreviousSecretHash      *string    `gorm:"column:previous_secret_hash"`
	PreviousSecretExpiresAt *time.Time `gorm:"column:previous_secret_expires_at"`
}

type Role struct {
	RoleID      int64
	RoleUUID    uuid.UUID
	TenantID    int64
	Name        string
	Description string
	Status      string
	IsDefault   bool
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// DeletedAt is REQUIRED on this projection, not decorative: GORM applies
	// the soft-delete scope only when the scanned struct declares it. Without
	// it, preloading this table returned rows that had been deleted — so
	// revoking a role or permission granted it forever.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (Role) TableName() string { return "roles" }

// ClientURI is a lightweight read-model of a client's registered URI, used to
// resolve/preload callback URIs attached to a registration flow.
type ClientURI struct {
	ClientURIID   int64     `gorm:"column:client_uri_id;primaryKey"`
	ClientURIUUID uuid.UUID `gorm:"column:client_uri_uuid"`
	TenantID      int64     `gorm:"column:tenant_id"`
	ClientID      int64     `gorm:"column:client_id"`
	URI           string    `gorm:"column:uri"`
	Type          string    `gorm:"column:type"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (ClientURI) TableName() string { return "client_uris" }

// Branding is a lightweight read-model used to resolve a branding template by
// UUID and surface its UUID/name on a registration flow.
type Branding struct {
	BrandingID   int64     `gorm:"column:branding_id;primaryKey"`
	BrandingUUID uuid.UUID `gorm:"column:branding_uuid"`
	TenantID     int64     `gorm:"column:tenant_id"`
	Name         string    `gorm:"column:name"`
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Branding) TableName() string { return "branding" }

type RoleRepositoryGetFilter struct {
	Name        *string
	Description *string
	IsDefault   *bool
	IsSystem    *bool
	Status      *string
	TenantID    int64
	Page        int
	Limit       int
	SortBy      string
	SortOrder   string
}

type UserRole struct {
	UserRoleID   int64     `gorm:"column:user_role_id;primaryKey"`
	UserRoleUUID uuid.UUID `gorm:"column:user_role_uuid"`
	UserID       int64
	RoleID       int64
	CreatedAt    time.Time
}

func (UserRole) TableName() string { return "user_roles" }

// SAMLSessionStore holds federation single-use markers (SAML RelayState and
// LogoutRequest IDs, exchanged upstream ID tokens) and SAML exchange grants.
// SET NX and GETDEL are atomic, so two concurrent replays cannot both pass
// (IDP-027).
type SAMLSessionStore interface {
	SetSession(ctx context.Context, key string, value any, ttl time.Duration) error
	SetSessionNX(ctx context.Context, key string, value any, ttl time.Duration) (bool, error)
	GetDelSession(ctx context.Context, key string, dest any) error
}

type TenantRepository interface {
	BaseRepositoryMethods[Tenant]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Tenant, error)
}

type UserRepository interface {
	BaseRepositoryMethods[User]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*User, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*User, error)
	FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*User, error)
	// FindByUsernameAndTenantID returns the user holding username in the
	// tenant, or nil.
	FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*User, error)
}

type UserIdentityRepository interface {
	BaseRepositoryMethods[UserIdentity]
	DeleteByID(ctx context.Context, id any) error
	FindByUserID(ctx context.Context, userID int64) ([]UserIdentity, error)
	// FindByIdentityProviderAndSub resolves an external identity by the
	// configured IdP that issued it. `sub` is unique only per issuer (OIDC Core
	// §2), so the IdP id — never the vendor slug, which two IdPs (or an IdP and
	// the built-in identities) can share — is part of the lookup key. tenantID
	// lets the (tenant_id, sub) unique index serve the query.
	FindByIdentityProviderAndSub(ctx context.Context, tenantID, identityProviderID int64, sub string) (*UserIdentity, error)
	// FindByTenantAndSub resolves the owner of a subject within a tenant. This is
	// the uniqueness key (migration 030), so it answers "is this sub taken, and
	// by whom" across every provider — which a provider-scoped lookup cannot.
	FindByTenantAndSub(ctx context.Context, tenantID int64, sub string) (*UserIdentity, error)
	FindByUserIDAndProvider(ctx context.Context, userID int64, provider string) (*UserIdentity, error)
	// FindByUserIDAndIdentityProviderID resolves the user's identity that belongs
	// to a specific configured IdP. Unlike FindByUserIDAndProvider it is
	// unambiguous when a user holds two identities with the same provider slug
	// (e.g. the built-in system "maintainerd" and an external federated
	// "maintainerd"), which differ only by identity_provider_id / sub.
	FindByUserIDAndIdentityProviderID(ctx context.Context, userID int64, idpID int64) (*UserIdentity, error)
	// FindByUserIDAndClientReachable is the identity whose `sub` the user carries
	// at this client — the same lookup every OAuth grant and password login uses,
	// so a federated login yields the same `sub` (IDP-014). Nil when none.
	FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*UserIdentity, error)
	CreateByTenantProviderSubIfAbsent(ctx context.Context, identity *UserIdentity) (*UserIdentity, bool, error)
	DeleteByUserID(ctx context.Context, userID int64) error
}

// TokenAudienceResolver is the OAuth token endpoint's audience and permissions
// rule, so federation tokens are addressed and scoped like OAuth ones (IDP-012).
type TokenAudienceResolver interface {
	// ResolveAudience returns the requested API identifier once it is verified
	// as an active API linked to the client, "" when none was requested, or a
	// validation error.
	ResolveAudience(ctx context.Context, tenantID, clientID int64, audience, resource string) (string, error)
	// UserPermissionNamesForAudience is the `permissions` claim for an access token addressed
	// to apiAudience.
	UserPermissionNamesForAudience(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error)
}

// AccessTokenMinter issues the federated login's access token. It owns `iss`
// and `aud`; wired in internal/app (ARC-022).
type AccessTokenMinter interface {
	MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error)
}

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Client, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*Client, error)
	FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*Client, error)
	// FindTokenExchangeGrant reports whether the client may exchange the
	// provider's tokens at /federation/token, and how it authenticates (IDP-015).
	// nil when the client is not connected to the provider.
	FindTokenExchangeGrant(ctx context.Context, clientID, identityProviderIdentifier string) (*TokenExchangeGrant, error)
	// FindRedirectURIs returns the client's registered URIs (redirect + others)
	// so SAML flows can validate a requested redirect_uri against them using the
	// same matcher the OIDC broker uses.
	FindRedirectURIs(ctx context.Context, clientID int64) ([]ClientURI, error)
}

type UserRoleRepository interface {
	BaseRepositoryMethods[UserRole]
	FindByUserID(ctx context.Context, userID int64) ([]UserRole, error)
	FindByUserIDAndRoleID(ctx context.Context, userID, roleID int64) (*UserRole, error)
	DeleteByUserIDAndRoleID(ctx context.Context, userID, roleID int64) error
}

type RoleRepository interface {
	BaseRepositoryMethods[Role]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Role, error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Role, error)
	FindPaginated(ctx context.Context, filter RoleRepositoryGetFilter) (*PaginationResult[Role], error)
}

// RegistrationFlowInviteCounter answers "is this registration flow still in use
// by a pending invite" so a flow cannot be deleted out from under one. Invites
// are owned by the invite domain; invite.InviteRepository serves it, because
// the invite service is built on this service (ADR-0005).
type RegistrationFlowInviteCounter interface {
	CountPendingByRegistrationFlowID(ctx context.Context, tenantID, registrationFlowID int64) (int64, error)
}

// RolePermissionNameReader lists the permission names a role carries, so the
// grantable-role cap can tell a self-service role from a management-plane one.
// Permissions are owned by iam; iam.RoleService serves it (ADR-0005).
type RolePermissionNameReader interface {
	PermissionNamesByRoleID(ctx context.Context, roleID int64) ([]string, error)
}

// RoleGranter answers whether the acting user may hand out a role
// (user.UserService).
type RoleGranter interface {
	MayGrantRole(ctx context.Context, userID, tenantID, roleID int64) (bool, error)
}

// ActorReader resolves the acting user for the provider and registration-flow
// tenant-isolation checks; user.ActorService serves it (ADR-0005).
type ActorReader interface {
	FindActor(ctx context.Context, userUUID uuid.UUID) (*shared.ActorRef, error)
}

// BrokeredSessionFinder lists the live sessions brokered through an identity
// provider, for upstream back-channel logout; authn.SessionRecordService
// serves it, as authn owns user_sessions (ADR-0005).
type BrokeredSessionFinder interface {
	FindBrokeredSessions(ctx context.Context, tenantID, identityProviderID int64, idpSessionID string, userID int64) ([]shared.SessionRef, error)
}

func ValidateTenantAccess(actor *shared.ActorRef, target *Tenant) error {
	var ids []int64
	if actor != nil {
		ids = actor.TenantIDs
	}
	var targetID int64
	if target != nil {
		targetID = target.TenantID
	}
	return tenancy.ActorAccess(actor != nil, ids, target != nil, targetID)
}

func toTenantServiceDataResult(t *Tenant) *TenantServiceDataResult {
	if t == nil {
		return nil
	}
	return &TenantServiceDataResult{
		TenantID:    t.TenantID,
		TenantUUID:  t.TenantUUID,
		Name:        t.Name,
		DisplayName: t.DisplayName,
		Description: t.Description,
		// Tenant identifier was dropped; the DNS-safe name is the slug.
		Identifier: t.Name,
		Status:     t.Status,
		IsSystem:   t.IsSystem,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
	}
}
