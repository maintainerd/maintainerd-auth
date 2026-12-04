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

type Role struct {
	RoleID    int64
	RoleUUID  uuid.UUID
	TenantID  int64
	Name      string
	Status    string
	IsDefault bool
	IsSystem  bool
	CreatedAt time.Time
	UpdatedAt time.Time
	// DeletedAt is REQUIRED on this projection, not decorative: GORM applies
	// the soft-delete scope only when the scanned struct declares it. Without
	// it, preloading this table returned rows that had been deleted — so
	// revoking a role or permission granted it forever.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (Role) TableName() string { return "roles" }

// ---------------------------------------------------------------------------
// Consumer repository interfaces
// ---------------------------------------------------------------------------

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	WithTx(tx *gorm.DB) ClientRepository
	FindSystem(ctx context.Context) (*Client, error)
	// FindSystemIdentityByTenantID returns the given tenant's active system
	// identity client (auth-identity). Invites open the identity app, so the
	// link is scoped to the *initiating* tenant's identity client — which also
	// determines the tenant subdomain the link points to.
	FindSystemIdentityByTenantID(ctx context.Context, tenantID int64) (*Client, error)
}

type RoleRepository interface {
	BaseRepositoryMethods[Role]
	WithTx(tx *gorm.DB) RoleRepository
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]Role, error)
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
	WithTx(tx *gorm.DB) RegistrationFlowRepository
	FindByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64, preloads ...string) (*RegistrationFlow, error)
}
