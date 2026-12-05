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

type User struct {
	UserID         int64
	UserUUID       uuid.UUID
	Username       string
	Email          string `gorm:"column:email;serializer:nullempty"`
	Status         string
	UserIdentities []UserIdentity `gorm:"foreignKey:UserID;references:UserID"`
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (User) TableName() string { return "users" }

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
	WithTx(tx *gorm.DB) TenantRepository
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Tenant, error)
}

type UserRepository interface {
	BaseRepositoryMethods[User]
	WithTx(tx *gorm.DB) UserRepository
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*User, error)
	// EffectivePermissions returns the permission rows a user actually holds in
	// a tenant, through active, non-deleted roles and permissions. It is the
	// authority for "may this actor grant this?" — see assertNoPrivilegeEscalation.
	EffectivePermissions(ctx context.Context, userID, tenantID int64) ([]shared.PermissionRef, error)
}

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	WithTx(tx *gorm.DB) ClientRepository
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Client, error)
}

// PolicySetCache stores the PDP's resolved policy set per principal, keyed by
// a version that every IAM invalidation bumps (D3). Implemented by
// *cache.Cache; ok=false and misses mean "read the database".
type PolicySetCache interface {
	PolicySetGeneration(ctx context.Context) (gen string, ok bool)
	GetPolicySet(ctx context.Context, gen, key string) ([]byte, bool)
	SetPolicySet(ctx context.Context, gen, key string, raw []byte, ttl time.Duration)
}

// PolicySetInvalidator retires every cached policy set.
type PolicySetInvalidator interface {
	InvalidatePolicySets(ctx context.Context)
}
