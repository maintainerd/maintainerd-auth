package client

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type API struct {
	APIID       int64     `gorm:"column:api_id"`
	APIUUID     uuid.UUID `gorm:"column:api_uuid"`
	TenantID    int64
	Name        string
	DisplayName string
	Description string
	Identifier  string
	Status      string
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (API) TableName() string { return "apis" }

type Permission struct {
	PermissionID   int64
	PermissionUUID uuid.UUID
	TenantID       int64
	APIID          int64 `gorm:"column:api_id"`
	Name           string
	Description    string
	Status         string
	IsSystem       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
	// DeletedAt is REQUIRED on this projection, not decorative: GORM applies
	// the soft-delete scope only when the scanned struct declares it. Without
	// it, preloading this table returned rows that had been deleted — so
	// revoking a role or permission granted it forever.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (Permission) TableName() string { return "permissions" }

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
	DeletedAt   gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (Tenant) TableName() string { return "tenants" }

type TenantServiceDataResult struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	Status      string
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type IdentityProvider struct {
	IdentityProviderID   int64
	IdentityProviderUUID uuid.UUID
	TenantID             int64
	Name                 string
	DisplayName          string
	Provider             string
	ProviderType         string
	Identifier           string `gorm:"column:identifier;serializer:nullempty"`
	Config               datatypes.JSON
	Status               string
	IsDefault            bool
	IsSystem             bool
	AllowRegistration    bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
	Tenant               *Tenant        `gorm:"foreignKey:TenantID;references:TenantID"`
	DeletedAt            gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (IdentityProvider) TableName() string { return "identity_providers" }

// APIReader resolves an API the client is linked to; iam.APIService serves it
// (ADR-0005).
type APIReader interface {
	// APIIDInTenant returns 0, nil when tenantID has no live API apiUUID.
	APIIDInTenant(ctx context.Context, apiUUID uuid.UUID, tenantID int64) (int64, error)
}

// PermissionReader resolves a permission the client is granted;
// iam.PermissionService serves it (ADR-0005).
type PermissionReader interface {
	// PermissionInTenant returns nil, nil when tenantID has no live permission
	// permissionUUID.
	PermissionInTenant(ctx context.Context, permissionUUID uuid.UUID, tenantID int64) (*shared.APIPermissionRef, error)
}

type Role struct {
	RoleID      int64     `gorm:"column:role_id"`
	RoleUUID    uuid.UUID `gorm:"column:role_uuid"`
	TenantID    int64
	Name        string
	Description string
	Status      string
	IsDefault   bool
	IsSystem    bool
	// DeletedAt is REQUIRED on this projection, not decorative: GORM applies
	// the soft-delete scope only when the scanned struct declares it. Without
	// it, preloading this table returned rows that had been deleted — so
	// revoking a role or permission granted it forever.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (Role) TableName() string { return "roles" }

// RoleReader resolves a role the client is assigned; iam.RoleService serves it
// (ADR-0005).
type RoleReader interface {
	// RoleIDInTenant returns 0, nil when tenantID has no live role roleUUID.
	RoleIDInTenant(ctx context.Context, roleUUID uuid.UUID, tenantID int64) (int64, error)
}

type IdentityProviderRepository interface {
	BaseRepositoryMethods[IdentityProvider]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*IdentityProvider, error)
	// FindByID resolves a provider from a connection's foreign key so the
	// built-in-provider guard can fail closed when the relation was not preloaded.
	FindByID(ctx context.Context, id any, preloads ...string) (*IdentityProvider, error)
}

// ActorReader resolves the acting user for the tenant-isolation check;
// user.ActorService serves it (ADR-0005).
type ActorReader interface {
	FindActor(ctx context.Context, userUUID uuid.UUID) (*shared.ActorRef, error)
}

type APIServiceDataResult struct {
	APIUUID     uuid.UUID
	Name        string
	DisplayName string
	Description string
	Identifier  string
	Status      string
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type PermissionServiceDataResult struct {
	PermissionUUID uuid.UUID
	Name           string
	Description    string
	API            *APIServiceDataResult
	Status         string
	IsSystem       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func toPermissionServiceDataResult(p *Permission) PermissionServiceDataResult {
	return PermissionServiceDataResult{
		PermissionUUID: p.PermissionUUID,
		Name:           p.Name,
		Description:    p.Description,
		Status:         p.Status,
		IsSystem:       p.IsSystem,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      p.UpdatedAt,
	}
}

type IdentityProviderServiceDataResult struct {
	IdentityProviderUUID uuid.UUID
	Name                 string
	DisplayName          string
	Provider             string
	ProviderType         string
	Identifier           string
	Status               string
	IsDefault            bool
	IsSystem             bool
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type ClientIdentityProviderServiceDataResult struct {
	ClientIdentityProviderUUID uuid.UUID
	IdentityProvider           IdentityProviderServiceDataResult
	IsDefault                  bool
	Enabled                    bool
	AllowTokenExchange         bool
	DisplayOrder               int
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
}
