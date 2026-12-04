package authn

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Repository projections and interfaces used by authn.
// ---------------------------------------------------------------------------
// Local aggregate structs — same underlying tables as owning domains.
// Cross-aggregate references are IDs only except for required navigational FKs.
// ---------------------------------------------------------------------------

type Tenant struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	// Identifier is the tenant slug. The tenants.identifier COLUMN was dropped —
	// the DNS-safe name is now the slug — so this must be gorm:"-" or every
	// SELECT through this projection asks for a column that no longer exists.
	// Mirrored from Name in AfterFind, matching internal/oauth's projection.
	Identifier string `gorm:"-"`
	Status     string
	IsSystem   bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (Tenant) TableName() string { return "tenants" }

// AfterFind mirrors the tenant name into Identifier (the slug) after every load.
func (t *Tenant) AfterFind(_ *gorm.DB) error {
	t.Identifier = t.Name
	return nil
}

type IdentityProvider struct {
	IdentityProviderID   int64
	IdentityProviderUUID uuid.UUID
	TenantID             int64
	Name                 string
	Provider             string
	ProviderType         string
	Identifier           string `gorm:"column:identifier;serializer:nullempty"`
	Status               string
	IsSystem             bool
	IsDefault            bool
	AllowRegistration    bool
	Tenant               *Tenant `gorm:"foreignKey:TenantID;references:TenantID"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DeletedAt            gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (IdentityProvider) TableName() string { return "identity_providers" }

type Client struct {
	ClientID   int64
	ClientUUID uuid.UUID
	TenantID   int64
	// IdentityProviderID, IdentityProvider and ConnectedProviders are filled by
	// the app adapter from client.Client; clients has no such column and GORM
	// never loads them through this projection (DAT-019).
	IdentityProviderID     int64 `gorm:"-"`
	Name                   string
	DisplayName            string
	ClientType             string
	Domain                 *string
	Identifier             *string
	Status                 string
	IsDefault              bool
	IsSystem               bool
	AccessTokenTTL         *int
	RefreshTokenTTL        *int
	RequiredACR            *string
	RequirePKCE            *bool
	SessionIdleTimeout     *int
	SessionAbsoluteTimeout *int
	BrandingID             *int64
	AllowRegistration      bool
	AllowMagicLink         bool `gorm:"column:allow_magic_link;not null;default:false"`
	// Tenant is preloaded by the client repository. Declaring it here is what
	// lets the token realm be derived from the tenant (stable across every read
	// path) rather than from IdentityProvider, which is a gorm:"-" phantom.
	Tenant             *Tenant                   `gorm:"foreignKey:TenantID;references:TenantID"`
	IdentityProvider   *IdentityProvider         `gorm:"-"`
	ConnectedProviders *[]ClientIdentityProvider `gorm:"-"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (Client) TableName() string { return "clients" }

type ClientIdentityProvider struct {
	ClientIdentityProviderID   int64
	ClientIdentityProviderUUID uuid.UUID
	TenantID                   int64
	ClientID                   int64
	IdentityProviderID         int64
	Enabled                    bool
	IsDefault                  bool
	IdentityProvider           *IdentityProvider `gorm:"-"`                 // filled by the app adapter (DAT-019)
	DeletedAt                  gorm.DeletedAt    `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (ClientIdentityProvider) TableName() string { return "client_identity_providers" }

type User struct {
	UserID                     int64
	UserUUID                   uuid.UUID
	TenantID                   int64
	Username                   string
	Fullname                   string `gorm:"-"`
	Email                      string `gorm:"column:email;serializer:nullempty"`
	Phone                      string `gorm:"column:phone;serializer:nullempty"`
	Password                   *string
	IsEmailVerified            bool
	IsPhoneVerified            bool
	Status                     string
	ForcePasswordChange        bool
	PasswordChangedAt          *time.Time
	TemporaryPasswordExpiresAt *time.Time
	IsTOTPEnabled              bool
	IsWebAuthnEnabled          bool       `gorm:"column:is_webauthn_enabled"`
	FirstMFAEnrolledAt         *time.Time `gorm:"column:first_mfa_enrolled_at"`
	LastLoginAt                *time.Time
	LoginCount                 int
	EmailVerifiedAt            *time.Time
	PhoneVerifiedAt            *time.Time
	ExternalID                 *string
	CreatedBy                  *int64
	UpdatedBy                  *int64
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
	DeletedAt                  gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (User) TableName() string { return "users" }

type UserIdentity struct {
	UserIdentityID     int64
	UserIdentityUUID   uuid.UUID
	TenantID           int64
	UserID             int64
	IdentityProviderID int64 `gorm:"column:identity_provider_id"`
	Provider           string
	Sub                string
	Metadata           datatypes.JSON
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (UserIdentity) TableName() string { return "user_identities" }

type UserToken struct {
	UserTokenID        int64
	UserTokenUUID      uuid.UUID
	UserID             int64
	TokenType          string
	Token              string
	ExpiresAt          *time.Time
	IsRevoked          bool
	IPAddress          *string
	UserAgent          *string
	LastUsedAt         *time.Time
	IdleTimeoutSeconds *int
	AbsoluteExpiresAt  *time.Time
	CreatedAt          time.Time
	UpdatedAt          *time.Time
}

func (UserToken) TableName() string { return "user_tokens" }

type UserRole struct {
	UserRoleID int64
	UserID     int64
	RoleID     int64
	CreatedAt  time.Time
}

func (UserRole) TableName() string { return "user_roles" }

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

type Invite struct {
	InviteID           int64
	InviteUUID         uuid.UUID
	TenantID           int64
	InvitedEmail       string
	RegistrationFlowID *int64
	// MemberRole is set on a tenant-membership invite (MTN-006).
	MemberRole *string
	Status     string
	ExpiresAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (Invite) TableName() string { return "invites" }

// TenantMembershipJoiner adds a newly registered account to its tenant's
// members inside the registration transaction; the accepted invite is the
// authorization (the tenant member service in production, MTN-006).
type TenantMembershipJoiner interface {
	JoinByInvite(ctx context.Context, tx *gorm.DB, tenantID, userID int64, role string) error
}

// ---------------------------------------------------------------------------
// Repository filter types
// ---------------------------------------------------------------------------

type ClientRepositoryGetFilter struct {
	TenantID           int64
	IdentityProviderID int64
	Name               *string
	Status             *string
	Page               int
	Limit              int
	SortBy             string
	SortOrder          string
}

type UserRepositoryGetFilter struct {
	TenantID  int64
	Status    *string
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
}

type IdentityProviderRepositoryGetFilter struct {
	TenantID  int64
	Status    *string
	Page      int
	Limit     int
	SortBy    string
	SortOrder string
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

// ---------------------------------------------------------------------------
// Repository interfaces (consumer-defined: authn specifies only what it needs)
// ---------------------------------------------------------------------------

// AccessTokenMinter issues the access token of every login and refresh. It
// owns `iss` and `aud`; wired in internal/app (ARC-022).
type AccessTokenMinter interface {
	MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error)
}

type ClientRepository interface {
	// No Create/CreateOrUpdate: authn never writes a client, and a save through
	// this projection would zero every column it does not carry (DAT-019).
	WithTx(tx *gorm.DB) ClientRepository
	FindByClientIDAndIdentityProvider(ctx context.Context, clientID, providerID string) (*Client, error)
	FindByIdentifier(ctx context.Context, identifier string) (*Client, error)
	FindSystem(ctx context.Context) (*Client, error)
	FindSystemByTenantIdentifier(ctx context.Context, tenantIdentifier string) (*Client, error)
	FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*Client, error)
	FindByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64) (*Client, error)
	FindByNameAndIdentityProvider(ctx context.Context, name string, ipID, tenantID int64) (*Client, error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Client, error)
	FindByClientID(ctx context.Context, clientID string, tenantID int64) (*Client, error)
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]Client, error)
	FindDefaultByTenantID(ctx context.Context, tenantID int64) (*Client, error)
	FindPaginated(ctx context.Context, filter ClientRepositoryGetFilter) (*PaginationResult[Client], error)
	SetStatusByUUID(ctx context.Context, id uuid.UUID, tenantID int64, status string) error
	DeleteByUUIDAndTenantID(ctx context.Context, id uuid.UUID, tenantID int64) error
}

type UserRepository interface {
	Create(ctx context.Context, entity *User) (*User, error)
	FindByID(ctx context.Context, id any, preloads ...string) (*User, error)
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*User, error)
	UpdateByID(ctx context.Context, id any, updatedData any) (*User, error)
	WithTx(tx *gorm.DB) UserRepository
	FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*User, error)
	FindByUsernameAndTenantID(ctx context.Context, username string, tenantID int64) (*User, error)
	FindByPhoneAndTenantID(ctx context.Context, phone string, tenantID int64) (*User, error)
	FindSuperAdmin(ctx context.Context) (*User, error)
	FindRoles(ctx context.Context, userID int64) ([]Role, error)
	FindBySubAndClientID(ctx context.Context, sub, clientID string) (*User, error)
	FindPaginated(ctx context.Context, filter UserRepositoryGetFilter) (*PaginationResult[User], error)
	SetEmailVerified(ctx context.Context, id uuid.UUID, verified bool) error
	SetStatus(ctx context.Context, id uuid.UUID, status string) error
	SetForcePasswordChange(ctx context.Context, id uuid.UUID, force bool) error
	UpdateEmail(ctx context.Context, id uuid.UUID, email string) error
	UpdateUsername(ctx context.Context, id uuid.UUID, username string) error
}

type UserIdentityRepository interface {
	Create(ctx context.Context, entity *UserIdentity) (*UserIdentity, error)
	WithTx(tx *gorm.DB) UserIdentityRepository
	FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*UserIdentity, error)
	FindByUserID(ctx context.Context, userID int64) ([]UserIdentity, error)
	FindByUserIDAndProvider(ctx context.Context, userID int64, provider string) (*UserIdentity, error)
	FindByIdentityProviderID(ctx context.Context, idpID int64) ([]UserIdentity, error)
	DeleteByUserID(ctx context.Context, userID int64) error
}

type IdentityProviderRepository interface {
	// Read-only projection (DAT-019).
	WithTx(tx *gorm.DB) IdentityProviderRepository
	FindByIdentifier(ctx context.Context, identifier string) (*IdentityProvider, error)
	FindByName(ctx context.Context, name string, tenantID int64) (*IdentityProvider, error)
	FindDefaultByTenantID(ctx context.Context, tenantID int64) (*IdentityProvider, error)
	FindPaginated(ctx context.Context, filter IdentityProviderRepositoryGetFilter) (*PaginationResult[IdentityProvider], error)
	FindAllByTenantID(ctx context.Context, tenantID int64) ([]IdentityProvider, error)
	FindByTenantAndProvider(ctx context.Context, tenantID int64, provider string) (*IdentityProvider, error)
}

type UserTokenRepository interface {
	Create(ctx context.Context, entity *UserToken) (*UserToken, error)
	WithTx(tx *gorm.DB) UserTokenRepository
	FindByUserID(ctx context.Context, userID int64) ([]UserToken, error)
	FindActiveTokensByUserID(ctx context.Context, userID int64) ([]UserToken, error)
	FindByUserIDAndTokenType(ctx context.Context, userID int64, tokenType string) ([]UserToken, error)
	RevokeByUUID(ctx context.Context, id uuid.UUID) error
	// ConsumeByUUID spends a single-use token (compare-and-set) and reports
	// whether this call spent it.
	ConsumeByUUID(ctx context.Context, id uuid.UUID) (bool, error)
	RevokeAllByUserID(ctx context.Context, userID int64) error
	DeleteByUserID(ctx context.Context, userID int64) error
	DeleteExpiredTokens(ctx context.Context, before time.Time) error
	FindActiveSessions(ctx context.Context, userID int64) ([]UserToken, error)
	FindActiveSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) (*UserToken, error)
	CountActiveSessions(ctx context.Context, userID int64) (int64, error)
	TouchSession(ctx context.Context, userID int64, sessionUUID uuid.UUID, now time.Time) error
	RevokeSessionByUUID(ctx context.Context, userID int64, sessionUUID uuid.UUID) error
	RevokeAllSessionsByUserID(ctx context.Context, userID int64) error
}

type RoleRepository interface {
	// Read-only projection (DAT-019).
	WithTx(tx *gorm.DB) RoleRepository
	FindPaginated(ctx context.Context, filter RoleRepositoryGetFilter) (*PaginationResult[Role], error)
	FindByNameAndTenantID(ctx context.Context, name string, tenantID int64) (*Role, error)
}

type UserRoleRepository interface {
	Create(ctx context.Context, entity *UserRole) (*UserRole, error)
	WithTx(tx *gorm.DB) UserRoleRepository
	FindByUserIDAndRoleID(ctx context.Context, userID, roleID int64) (*UserRole, error)
}

type InviteRepository interface {
	// Read-only projection (DAT-019).
	WithTx(tx *gorm.DB) InviteRepository
	FindByToken(ctx context.Context, token string) (*Invite, error)
	FindByTokenForUpdate(ctx context.Context, token string) (*Invite, error)
	MarkAsUsed(ctx context.Context, inviteUUID uuid.UUID) error
}

type UserPasswordHistoryRepository interface {
	WithTx(tx *gorm.DB) UserPasswordHistoryRepository
	AddEntry(ctx context.Context, userID int64, hash string) error
	FindRecentHashes(ctx context.Context, userID int64, count int) ([]string, error)
	PruneExcess(ctx context.Context, userID int64, keepCount int) error
}

// LockoutRules is the effective lockout policy for a single failure, projected
// from security.RateLimitConfig. Passing it as a value keeps the repository
// honest about every field it must honor — the previous signature took only
// max-attempts and a flat duration, silently ignoring the observation window,
// progressive escalation, permanent-lock and notify settings.
type LockoutRules struct {
	MaxAttempts       int
	BaseDuration      time.Duration
	ObservationWindow time.Duration
	Progressive       bool
	MaxDuration       time.Duration
	ProgressionReset  time.Duration
	AutoUnlock        bool
}

// LockoutResult reports the state after recording a failure. JustLocked is true
// only on the transition from unlocked to locked, so the caller fires the user
// notification exactly once per lockout.
type LockoutResult struct {
	Locked     bool
	JustLocked bool
}

type UserLockoutRepository interface {
	// RecordFailure records one failed attempt and applies the lockout policy
	// atomically (row-locked), honoring the observation window, progressive
	// escalation, and permanent-lock (auto_unlock=false) rules.
	RecordFailure(ctx context.Context, tenantID int64, identifier, ip string, rules LockoutRules) (LockoutResult, error)
	// IsLocked reports whether the identifier is currently locked — either a
	// timed lock still in the future or a permanent lock.
	IsLocked(ctx context.Context, tenantID int64, identifier string) (bool, error)
	ClearLockout(ctx context.Context, tenantID int64, identifier string) error
	ResetExpiredLockouts(ctx context.Context) (int64, error)
	// DeleteStale removes unlocked rows untouched since before, so one row per
	// identifier an attacker typed does not stay forever (DAT-010).
	DeleteStale(ctx context.Context, before time.Time) (int64, error)
}

type RegistrationFlowRoleRepository interface {
	WithTx(tx *gorm.DB) RegistrationFlowRoleRepository
	FindByID(ctx context.Context, registrationFlowID int64) (*RegistrationFlow, error)
	// FindByNameAndClientTenant resolves a public registration link by flow name.
	// The tenant is part of the predicate because this lookup decides which roles
	// a new user is granted — a client match alone is existence, not ownership.
	FindByNameAndClientTenant(ctx context.Context, name string, clientID, tenantID int64) (*RegistrationFlow, error)
	// FindGrantableRoleIDsByRegistrationFlowID is the AUTHORITATIVE redeem-time
	// gate on what a registration flow may grant. It returns only roles that are
	// same-tenant, active, non-system, not soft-deleted, and carry no
	// management-plane permission.
	//
	// The cap is also applied when an admin attaches a role (idp
	// assertRolesGrantable), but that is a time-of-check test: a role's
	// permissions can change afterwards. This is the time-of-use test, so a role
	// that later gained an administrative permission stops being granted.
	FindGrantableRoleIDsByRegistrationFlowID(ctx context.Context, registrationFlowID, tenantID int64) ([]int64, error)
}

// RegistrationFlow is the explicitly selected registration policy. CRUD is
// owned by idp; registration only needs the selection, policy, and role fields.
type RegistrationFlow struct {
	RegistrationFlowID   int64
	TenantID             int64
	ClientID             int64
	Status               string
	VerificationRequired bool
	RequiredFields       datatypes.JSON
	// IsSystem marks a seeded, privileged flow (e.g. owner onboarding, which
	// grants super-admin). Such flows are invite-only and must never be
	// redeemable from a self-service registration link.
	IsSystem bool
}

type UserConsentRecorder interface {
	Record(ctx context.Context, tx *gorm.DB, userID, tenantID int64, consentType, policyVersion, ipAddress, userAgent string) error
}

// AccessTokenRevoker is the narrow interface authn needs to record access-token
// revocations in the persistent store at logout time (RFC 7009 compliance).
// Implemented by oauth.TokenRevocationService; injected via SetTokenRevoker.
type AccessTokenRevoker interface {
	Revoke(ctx context.Context, tenantID int64, jti, tokenType, reason string, expiresAt time.Time, revokedByUserID *int64, revokedByClientID *int64) error
}
