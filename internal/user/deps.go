package user

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SessionService is the authn session service as the account service uses it:
// revoke one or every session of the caller. authn.SessionService satisfies it.
type SessionService interface {
	RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error
	RevokeAllSessions(ctx context.Context, userID int64, reason string) error
}

// SessionEnder ends every live session of a user, in the transaction ctx
// carries; authn.SessionRecordService serves it, as authn owns user_sessions
// (ADR-0005).
type SessionEnder interface {
	EndSessions(ctx context.Context, userID int64, sessionUUID *uuid.UUID, reason string) error
}

// SessionLister lists the caller's active sessions for the account handler.
type SessionLister interface {
	ListSessions(ctx context.Context, userID int64) ([]*SessionDataResult, error)
}

// IdentityUnlinker is the consumer-side view of the idp federation service that
// the admin user handler depends on to unlink a target user's external
// (federated) identity. It lives here so the user package does not import idp;
// the wiring layer injects the idp federation service, which satisfies it.
type IdentityUnlinker interface {
	AdminUnlinkIdentity(ctx context.Context, tenantID int64, actorUserID int64, userUUID uuid.UUID, identityUUID string) error
}

// UserLockoutClearer clears a user's failed-login lockout state. Implemented by
// the authn user-lockout repository (structurally satisfied) and injected by the
// wiring layer, so the user package doesn't depend on authn.
type UserLockoutClearer interface {
	ClearLockout(ctx context.Context, tenantID int64, identifier string) error
}

type Tenant struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	Status      string
	IsSystem    bool
	Metadata    datatypes.JSON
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
	Metadata    datatypes.JSON
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Role struct {
	RoleID          int64
	RoleUUID        uuid.UUID
	TenantID        int64
	Name            string
	Description     string
	IsDefault       bool
	IsSystem        bool
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Tenant          *Tenant          `gorm:"foreignKey:TenantID;references:TenantID"`
	RolePermissions []RolePermission `gorm:"foreignKey:RoleID;references:RoleID"`
	Permissions     []Permission     `gorm:"many2many:role_permissions;joinForeignKey:RoleID;joinReferences:PermissionID"`
	// DeletedAt is REQUIRED on this projection, not decorative: GORM applies
	// the soft-delete scope only when the scanned struct declares it. Without
	// it, preloading this table returned rows that had been deleted — so
	// revoking a role or permission granted it forever.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

type Permission struct {
	PermissionID   int64     `gorm:"column:permission_id;primaryKey"`
	PermissionUUID uuid.UUID `gorm:"column:permission_uuid"`
	Name           string    `gorm:"column:name"`
	Description    string    `gorm:"column:description"`
	Status         string    `gorm:"column:status"`
	IsSystem       bool      `gorm:"column:is_system"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
	// DeletedAt is REQUIRED on this projection, not decorative: GORM applies
	// the soft-delete scope only when the scanned struct declares it. Without
	// it, preloading this table returned rows that had been deleted — so
	// revoking a role or permission granted it forever.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (Permission) TableName() string { return "permissions" }

func (Role) TableName() string { return "roles" }

type RolePermission struct {
	RolePermissionID int64
	RoleID           int64
	PermissionID     int64
	Permission       Permission `gorm:"foreignKey:PermissionID;references:PermissionID"`
}

func (RolePermission) TableName() string { return "role_permissions" }

type RoleServiceDataResult struct {
	RoleUUID    uuid.UUID
	Name        string
	Description string
	IsDefault   bool
	IsSystem    bool
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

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

type Client struct {
	ClientID    int64
	ClientUUID  uuid.UUID
	TenantID    int64
	Name        string
	DisplayName string
	ClientType  string
	Domain      *string
	Identifier  *string
	Status      string
	IsDefault   bool
	IsSystem    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// clients has no identity_provider_id (connections live in
	// client_identity_providers), so this is never loaded (DAT-019).
	IdentityProvider *IdentityProvider `gorm:"-"`
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
	// Tenant names the token realm; loaded only by the recovery-login lookup.
	Tenant *Tenant `gorm:"foreignKey:TenantID;references:TenantID"`
}

func (Client) TableName() string { return "clients" }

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
	CreatedAt            time.Time
	UpdatedAt            time.Time
	Tenant               *Tenant `gorm:"foreignKey:TenantID;references:TenantID"`
	// Soft-delete scope: without this field GORM returns deleted rows (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (IdentityProvider) TableName() string { return "identity_providers" }

type UserMFABackupCode struct {
	BackupCodeID   int64
	BackupCodeUUID uuid.UUID
	UserID         int64
	CodeHash       string
	Used           bool
	UsedAt         *time.Time
	CreatedAt      time.Time
}

func (UserMFABackupCode) TableName() string { return "user_mfa_backup_codes" }

type TenantRepository interface {
	BaseRepositoryMethods[Tenant]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Tenant, error)
	// FindSystem resolves the system tenant. Membership candidates are drawn
	// from it, and it is resolved server-side so a caller cannot aim the lookup
	// at an arbitrary tenant.
	FindSystem(ctx context.Context) (*Tenant, error)
}

type RoleRepository interface {
	BaseRepositoryMethods[Role]
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*Role, error)
	FindByUUIDs(ctx context.Context, uuids []string, preloads ...string) ([]Role, error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Role, error)
	FindPaginated(ctx context.Context, filter RoleRepositoryGetFilter) (*PaginationResult[Role], error)
}

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	FindByID(ctx context.Context, id any, preloads ...string) (*Client, error)
	FindByIDs(ctx context.Context, ids []int64) ([]Client, error)
	FindByUUIDAndTenantID(ctx context.Context, clientUUID uuid.UUID, tenantID int64) (*Client, error)
	FindDefaultByTenantID(ctx context.Context, tenantID int64) (*Client, error)
	FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*Client, error)
	// FindByIdentifier resolves a client by its OAuth client_id. The auth
	// middleware needs it because the client is now a property of the REQUEST,
	// not of the identity.
	FindByIdentifier(ctx context.Context, identifier string) (*Client, error)
}

type IdentityProviderRepository interface {
	BaseRepositoryMethods[IdentityProvider]
	FindByID(ctx context.Context, id any, preloads ...string) (*IdentityProvider, error)
	FindByIdentifier(ctx context.Context, identifier string) (*IdentityProvider, error)
	FindDefaultByTenantID(ctx context.Context, tenantID int64) (*IdentityProvider, error)
}

type UserMFABackupCodeRepository interface {
	BaseRepositoryMethods[UserMFABackupCode]
	CreateBulk(ctx context.Context, codes []*UserMFABackupCode) error
	// No FindByUserIDAndCodeHash here: backup codes are stored as bcrypt hashes,
	// which are salted, so a lookup keyed on a deterministic hash of the
	// submitted code can never match a row. Verification must load the unused
	// codes and bcrypt-compare each one (see accountService.VerifyBackupCode).
	FindUnusedByUserID(ctx context.Context, userID int64) ([]UserMFABackupCode, error)
	MarkUsed(ctx context.Context, id int64) error
	DeleteAllByUserID(ctx context.Context, userID int64) error
}
