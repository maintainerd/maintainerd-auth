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

// FederationRemover removes the workload identity federations of a client being
// deleted; federation.WorkloadIdentityFederationRepository serves it (IAM-043).
// It joins the transaction ctx carries.
type FederationRemover interface {
	DeleteByClientID(ctx context.Context, tenantID, clientID int64) error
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
	// RoleIsActive reports whether the role may still be assigned (IAM-035).
	RoleIsActive(ctx context.Context, roleID int64) (bool, error)
	// RolePermissionRefs lists what assigning the role confers: its live
	// permissions, active or not (fail closed).
	RolePermissionRefs(ctx context.Context, roleID int64) ([]shared.PermissionRef, error)
}

// ServiceReader resolves the service a client is bound to; iam.ServiceService
// serves it (ADR-0005).
type ServiceReader interface {
	// ServiceInTenant returns nil, nil when tenantID has no live service serviceUUID.
	ServiceInTenant(ctx context.Context, serviceUUID uuid.UUID, tenantID int64) (*shared.ServiceRef, error)
	// ServicePolicyDocuments returns the documents of the service's live
	// policies, active or not (fail closed).
	ServicePolicyDocuments(ctx context.Context, serviceID int64) ([][]byte, error)
}

// IdentityProviderReader resolves the identity providers a client connects to;
// idp.IdentityProviderService serves it (ADR-0005). Another tenant's provider
// answers like a missing one.
type IdentityProviderReader interface {
	// ProviderInTenant returns the provider's id and name, 0 on a miss.
	ProviderInTenant(ctx context.Context, providerUUID uuid.UUID, tenantID int64) (int64, string, error)
	// BuiltInProviderID returns the tenant's active built-in provider, 0 when none.
	BuiltInProviderID(ctx context.Context, tenantID int64) (int64, error)
	// ProviderIsSystem resolves a connection's provider so the built-in guard
	// can fail closed when the relation was not preloaded.
	ProviderIsSystem(ctx context.Context, tenantID, id int64) (isSystem, found bool, err error)
}

// BrandingReader resolves the theme a client uses; branding.BrandingService
// serves it (ADR-0005).
type BrandingReader interface {
	// BrandingIDInTenant returns 0 when tenantID has no live theme brandingUUID.
	BrandingIDInTenant(ctx context.Context, brandingUUID uuid.UUID, tenantID int64) (int64, error)
}

// ActorReader resolves the acting user for the tenant-isolation check;
// user.ActorService serves it (ADR-0005).
type ActorReader interface {
	FindActor(ctx context.Context, userUUID uuid.UUID) (*shared.ActorRef, error)
	// EffectivePermissions returns the permissions the user can exercise in
	// tenantID right now, for the client-grant escalation guard.
	EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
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
