package invite

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"gorm.io/gorm"
)

// Tenant and User are type aliases for the cache auth types so test helpers
// can pass them directly into authctx.AuthContext.
type Tenant = authctx.AuthTenant
type User = authctx.AuthUser

type TenantRecord struct {
	TenantID   int64
	TenantUUID uuid.UUID
	Name       string
	Status     string
	IsSystem   bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (TenantRecord) TableName() string { return "tenants" }

type IdentityProvider struct {
	IdentityProviderID int64
	TenantID           int64
	Identifier         string `gorm:"column:identifier;serializer:nullempty"`
	Status             string
	Tenant             *Tenant `gorm:"-"` // navigational, not a real FK join in this package
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (IdentityProvider) TableName() string { return "identity_providers" }

type Client struct {
	ClientID   int64
	ClientUUID uuid.UUID
	TenantID   int64
	Name       string
	Domain     *string
	Identifier *string
	Status     string
	IsDefault  bool
	IsSystem   bool
	// clients has no identity_provider_id (connections live in
	// client_identity_providers), so this is never loaded (DAT-019).
	IdentityProvider *IdentityProvider `gorm:"-"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Client) TableName() string { return "clients" }

// ---------------------------------------------------------------------------
// Consumer repository interfaces
// ---------------------------------------------------------------------------

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	FindSystem(ctx context.Context) (*Client, error)
	// FindSystemIdentityByTenantID returns the given tenant's active system
	// identity client (auth-identity). Invites open the identity app, so the
	// link is scoped to the *initiating* tenant's identity client — which also
	// determines the tenant subdomain the link points to.
	FindSystemIdentityByTenantID(ctx context.Context, tenantID int64) (*Client, error)
}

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

type RegistrationFlowRepository interface {
	BaseRepositoryMethods[RegistrationFlow]
	FindByID(ctx context.Context, id any, preloads ...string) (*RegistrationFlow, error)
	FindByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64, preloads ...string) (*RegistrationFlow, error)
}
