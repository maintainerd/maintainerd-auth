package iam

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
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

type UserIdentity struct {
	UserIdentityID   int64     `gorm:"column:user_identity_id;primaryKey"`
	UserIdentityUUID uuid.UUID `gorm:"column:user_identity_uuid;unique"`
	TenantID         int64     `gorm:"column:tenant_id"`
	UserID           int64     `gorm:"column:user_id"`
	Sub              string    `gorm:"column:sub"`
	Tenant           *Tenant   `gorm:"foreignKey:TenantID;references:TenantID"`
}

func (UserIdentity) TableName() string { return "user_identities" }

type Client struct {
	ClientID   int64
	ClientUUID uuid.UUID
	TenantID   int64
	Name       string
	Status     string
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (Client) TableName() string { return "clients" }

type UserRole struct {
	UserRoleID uuid.UUID
	UserID     int64
	RoleID     int64
}

func (UserRole) TableName() string { return "user_roles" }

type UserToken struct {
	UserTokenID int64
	UserID      int64
	IsRevoked   bool
}

func (UserToken) TableName() string { return "user_tokens" }

type TenantRepository interface {
	BaseRepositoryMethods[Tenant]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Tenant, error)
}

// ActorReader is the acting user as iam's tenant-isolation and containment
// checks need it; user.ActorService serves it (ADR-0005).
type ActorReader interface {
	// FindActor returns nil, nil when no live user has this uuid.
	FindActor(ctx context.Context, userUUID uuid.UUID) (*shared.ActorRef, error)
	// EffectivePermissions returns the permission rows a user actually holds in
	// a tenant, through active, non-deleted roles and permissions. It is the
	// authority for "may this actor grant this?" — see assertNoPrivilegeEscalation.
	EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
}

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Client, error)
}

// PolicySetCache stores the PDP's resolved policy set per principal, keyed by
// a version that every IAM invalidation bumps (D3). Implemented by
// *cache.Cache; ok=false and misses mean "read the database".
type PolicySetCache interface {
	PolicySetGeneration(ctx context.Context) (gen string, ok bool)
	GetPolicySet(ctx context.Context, gen, key string) ([]byte, bool)
	SetPolicySet(ctx context.Context, gen, key string, raw []byte, ttl time.Duration)
	// LocalPolicySet and KeepLocalPolicySet keep the decoded set in process
	// under the same generation, purged by the same invalidations (IAM-034).
	LocalPolicySet(gen, key string, now time.Time) (value any, epoch uint64, ok bool)
	KeepLocalPolicySet(gen, key string, epoch uint64, value any, expires time.Time)
}

// PolicySetInvalidator retires every cached policy set.
type PolicySetInvalidator interface {
	InvalidatePolicySets(ctx context.Context)
}
