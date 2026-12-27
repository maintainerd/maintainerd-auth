package invite

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/gorm"
)

// Tenant and User are type aliases for the cache auth types so test helpers
// can pass them directly into authctx.AuthContext.
type Tenant = authctx.AuthTenant
type User = authctx.AuthUser

// ClientReader is the client domain's side of an invite (client.ClientService).
type ClientReader interface {
	// SystemIdentityClient returns the tenant's active system identity client
	// (auth-identity), or nil. Invites open the identity app, so the link is
	// scoped to the *initiating* tenant's identity client, which also decides
	// the tenant subdomain the link points to.
	SystemIdentityClient(ctx context.Context, tenantID int64) (*shared.ClientRef, error)
	ClientRef(ctx context.Context, clientID int64) (*shared.ClientRef, error)
	MatchRedirectURI(ctx context.Context, tenantID, clientID int64, candidate string) (mismatch, err error)
}

// RegistrationFlowReader is idp's side of an invite (idp.RegistrationFlowService).
type RegistrationFlowReader interface {
	InviteFlow(ctx context.Context, registrationFlowUUID uuid.UUID, tenantID int64) (*shared.RegistrationFlowRef, error)
	FlowRoleIDs(ctx context.Context, registrationFlowID int64) ([]int64, error)
}

// RoleGranter answers whether the inviter may hand out a role (user.UserService).
type RoleGranter interface {
	MayGrantRole(ctx context.Context, userID, tenantID, roleID int64) (bool, error)
}

// UserEmailReader answers whether a tenant already has a user with an email
// (user.UserRepository, through an adapter in app). The comparison is
// case-insensitive.
type UserEmailReader interface {
	EmailTaken(ctx context.Context, tenantID int64, email string) (bool, error)
}

// TenantSlugReader names the invite's tenant for its link (tenant.TenantService).
type TenantSlugReader interface {
	TenantSlug(ctx context.Context, tenantID int64) (name string, isSystem bool, err error)
	TenantDisplayName(ctx context.Context, tenantID int64) (string, error)
}

// RegistrationFlow is only the Invite.RegistrationFlow relation the invite
// list preloads for the flow's uuid and name (ARC-004 row 21).
type RegistrationFlow struct {
	RegistrationFlowID   int64
	RegistrationFlowUUID uuid.UUID
	TenantID             int64
	Name                 string
	IsSystem             bool
	Status               string
	CreatedAt            time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (RegistrationFlow) TableName() string { return "registration_flows" }
