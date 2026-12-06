package tenant

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// TenantSeeder seeds the per-tenant baseline (roles, permissions, client, idp,
// branding, etc.) for a newly created tenant. It is implemented by an app-layer
// adapter over internal/setup/seeder; the tenant package cannot call the seeder
// directly because the seeder imports tenant (import cycle). The seed joins
// the tenant-creation transaction ctx carries.
type TenantSeeder interface {
	SeedTenant(ctx context.Context, tenantID int64) error
}

// Consumer-defined interfaces and projection types for upstream domains.
// tenant declares the shape of data it needs from the user domain so it does
// not import the user package directly (avoiding an import cycle). The user
// domain provides adapters that satisfy these interfaces; wiring injects them.

// MemberUser is tenant's projection of a user, used when listing tenant members.
type MemberUser struct {
	UserID          int64
	UserUUID        uuid.UUID
	TenantID        int64
	Username        string
	Fullname        string
	Email           string
	Phone           string
	IsEmailVerified bool
	IsPhoneVerified bool
	Status          string
	Metadata        datatypes.JSON
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// UserReader is the subset of the user domain that tenant needs to resolve
// member user details.
type UserReader interface {
	FindByUUID(ctx context.Context, userUUID uuid.UUID) (*MemberUser, error)
	FindByID(ctx context.Context, userID int64) (*MemberUser, error)
}

// MemberInviter emails a tenant-membership invite (the invite service in
// production, MTN-006) and returns the invite's UUID.
type MemberInviter interface {
	SendMemberInvite(ctx context.Context, tenantID int64, email string, inviterUserID int64, role string) (uuid.UUID, error)
}

// SecurityNotifier tells the account holder at to about a security-relevant
// change, best effort (email.SendSecurityNotice in production).
type SecurityNotifier func(ctx context.Context, tenantID int64, to, change string)

// UserAccessInvalidator revokes the tokens and cached authorization of users
// whose access changed (iam's AuthorizationTokenInvalidator in production).
type UserAccessInvalidator interface {
	InvalidateUsers(ctx context.Context, userIDs ...int64) error
}

// UserProvisioner copies a user record into a target tenant with the same
// credentials. It is used when adding a member to a tenant: if the user does
// not already have a record in the target tenant, a copy is created so the
// user can log in there with the same credentials. user.UserService satisfies
// it.
type UserProvisioner interface {
	EnsureUserInTenant(ctx context.Context, userUUID uuid.UUID, targetTenantID int64) (userID int64, err error)
}

// OwnerRoleGranter grants and revokes the IAM role that matches tenant
// ownership. Both calls participate in the tenant membership transaction ctx
// carries, so ownership and its matching IAM role cannot drift apart.
type OwnerRoleGranter interface {
	GrantRoleByName(ctx context.Context, userID, tenantID int64, roleName string) error
	RevokeRoleByName(ctx context.Context, userID, tenantID int64, roleName string) error
}

// SurfaceClient is tenant's projection of a client's public fields, used by the
// domain-bootstrap endpoint to advertise the seeded system client for a surface.
type SurfaceClient struct {
	ClientID    string
	Name        string
	DisplayName string
	ClientType  string
}

// SurfaceClientReader resolves the seeded system client for a tenant on a given
// frontend surface ("identity" or "console"). It is implemented by an app-layer
// adapter over the client service so the tenant package does not import client
// (avoiding a cross-domain dependency). tenantName is the DNS slug; surface is
// one of shared.FrontendSurfaceIdentity / shared.FrontendSurfaceConsole.
type SurfaceClientReader interface {
	GetSurfaceClient(ctx context.Context, tenantName, surface string) (*SurfaceClient, error)
}

// SurfaceConnection is tenant's projection of one federated login option
// (identity provider) enabled on a surface client, used by the domain-bootstrap
// endpoint so the hosted login page can render provider buttons at init.
type SurfaceConnection struct {
	Identifier   string
	DisplayName  string
	Provider     string
	ProviderType string
	IsDefault    bool
	DisplayOrder int
}

// SurfaceConnectionsReader lists the enabled identity-provider connections for a
// client identifier, ordered by display order. Like SurfaceClientReader it is
// implemented by an app-layer adapter — here over the oauth connections service
// — so the tenant package does not import oauth. clientIdentifier is the public
// OAuth client_id, not the internal row ID.
type SurfaceConnectionsReader interface {
	ListSurfaceConnections(ctx context.Context, clientIdentifier string) (SurfaceLoginMethods, error)
}

// SurfaceLoginMethods is the set of login options enabled on a surface client:
// the federated providers plus the passwordless toggle. Password and
// registration availability already reach the app through other bootstrap
// fields, so they are not duplicated here.
type SurfaceLoginMethods struct {
	Connections      []SurfaceConnection
	MagicLinkEnabled bool
}

// AccessActor exposes the tenant-relevant identity data needed for access
// control checks. The user domain implements this on its User.
type AccessActor interface {
	AccessIdentities() []AccessIdentity
}

// AccessIdentity is one of an actor's identities with the tenant facts needed
// for access control.
type AccessIdentity struct {
	TenantID       int64
	TenantIsSystem bool
}
