package user

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// ChangeEmailRequestDTO is the request to initiate an email address change.
type ChangeEmailRequestDTO struct {
	NewEmail        string `json:"new_email"`
	CurrentPassword string `json:"current_password"`
}

// VerifyEmailChangeDTO is the request to confirm an email change via OTP.
type VerifyEmailChangeDTO struct {
	OTP string `json:"otp"`
}

// ChangeUsernameDTO is the request to change a username.
type ChangeUsernameDTO struct {
	NewUsername     string `json:"new_username"`
	CurrentPassword string `json:"current_password"`
}

// ChangePasswordDTO is the request to rotate the authenticated user's own
// password. Both fields are required; no length or composition rules are
// declared here on purpose — those belong to the tenant's password policy, and
// duplicating them at the DTO layer is how the two drift apart.
type ChangePasswordDTO struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// ChangePasswordResponseDTO reports what happened to the user's other sessions,
// so the client can tell them rather than leaving them to discover it.
type ChangePasswordResponseDTO struct {
	OtherSessionsRevoked bool `json:"other_sessions_revoked"`
	// ReauthenticationRequired is true when the caller's own session could not
	// be identified and everything was revoked as the safe fallback.
	ReauthenticationRequired bool `json:"reauthentication_required"`
}

// AccountDeleteDTO is the request to permanently delete an account.
type AccountDeleteDTO struct {
	CurrentPassword string `json:"current_password"`
}

// AccountDeletionResponseDTO says when the account is erased (D1).
type AccountDeletionResponseDTO struct {
	ScheduledFor time.Time `json:"scheduled_for"`
	// Erased is true when the grace period is 0 and the account is already gone.
	Erased bool `json:"erased"`
}

// AccountDeletionCancelDTO carries the emailed cancel token.
type AccountDeletionCancelDTO struct {
	Token string `json:"token"`
}

// AccountExportDTO is the response payload for account data export.
type AccountExportDTO struct {
	// SchemaVersion lets a consumer of the machine-readable export detect
	// shape changes.
	SchemaVersion   string         `json:"schema_version"`
	UserUUID        string         `json:"user_id"`
	Username        string         `json:"username"`
	Email           string         `json:"email"`
	Phone           string         `json:"phone"`
	IsEmailVerified bool           `json:"is_email_verified"`
	EmailVerifiedAt *time.Time     `json:"email_verified_at,omitempty"`
	IsPhoneVerified bool           `json:"is_phone_verified"`
	PhoneVerifiedAt *time.Time     `json:"phone_verified_at,omitempty"`
	ExternalID      *string        `json:"external_id,omitempty"`
	Metadata        datatypes.JSON `json:"metadata,omitempty"`
	LastLoginAt     *time.Time     `json:"last_login_at,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	Profile         interface{}    `json:"profile,omitempty"`
	Roles           []string       `json:"roles"`
	Settings        interface{}    `json:"settings,omitempty"`
	// Records holds every other personal-data category, keyed by category
	// (identities, profiles, sessions, consents, devices, MFA enrolments,
	// account-link requests, OAuth consents, recent auth events). Secrets are
	// never selected (IDP-021).
	Records map[string][]map[string]any `json:"records"`
}

// SendPhoneVerificationDTO is the request to send an SMS OTP to verify a phone number.
type SendPhoneVerificationDTO struct {
	Phone string `json:"phone"`
}

// VerifyPhoneDTO is the request to verify a phone number with an SMS OTP.
type VerifyPhoneDTO struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

// VerifyBackupCodeDTO is the request to recover an account via a backup code.
// Password is the first factor; the backup code is the second. See Validate.
type VerifyBackupCodeDTO struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	Code       string `json:"code"`
	ClientID   string `json:"client_id"`
	ProviderID string `json:"provider_id"`
}

type ProfileRequestDTO struct {
	// Basic Identity Information
	FirstName   string  `json:"first_name"`
	MiddleName  *string `json:"middle_name,omitempty"`
	LastName    *string `json:"last_name,omitempty"`
	DisplayName *string `json:"display_name,omitempty"`

	// Personal Information
	Birthdate *string `json:"birthdate,omitempty"` // YYYY-MM-DD format
	Gender    *string `json:"gender,omitempty"`

	// Contact Information (transient — not stored on profile)
	Email *string `json:"email,omitempty"`

	// Preference
	Timezone *string `json:"timezone,omitempty"`
	Language *string `json:"language,omitempty"`

	// Media & Assets
	ProfileURL *string `json:"profile_url,omitempty"`

	// Extended data (custom fields — use metadata.address for OIDC address claim)
	Metadata map[string]any `json:"metadata,omitempty"`
}

// validateDateFormat ensures the date is in "YYYY-MM-DD" format.
type ProfileResponseDTO struct {
	ProfileUUID string `json:"profile_id"`

	// Basic Identity Information
	FirstName   string  `json:"first_name"`
	MiddleName  *string `json:"middle_name,omitempty"`
	LastName    *string `json:"last_name,omitempty"`
	DisplayName *string `json:"display_name,omitempty"`

	// Personal Information
	//
	// Birthdate is a *string in the same "YYYY-MM-DD" shape the request DTO
	// declares. It used to be a *time.Time, which serialized as RFC3339
	// ("1990-01-25T00:00:00Z"), so echoing a GET response straight back on a PUT
	// failed validateDateFormat — the read and write halves of the same field
	// disagreed on its format. A birthdate is a calendar date, not an instant:
	// the time-of-day and UTC offset RFC3339 forces on it were never meaningful.
	Birthdate *string `json:"birthdate,omitempty"`
	Gender    *string `json:"gender,omitempty"`

	// Contact Information (transient)
	Email *string `json:"email,omitempty"`

	// Preference
	Timezone *string `json:"timezone,omitempty"`
	Language *string `json:"language,omitempty"`

	// Media & Assets (auth-centric)
	ProfileURL *string `json:"profile_url,omitempty"`

	// Extended data (includes OIDC address claim as metadata.address)
	Metadata map[string]any `json:"metadata"`

	// Profile state
	IsDefault bool `json:"is_default"`

	// System Fields
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ProfileFilterDTO for filtering and paginating profiles
type ProfileFilterDTO struct {
	FirstName *string `json:"first_name,omitempty"`
	LastName  *string `json:"last_name,omitempty"`
	Email     *string `json:"email,omitempty"`
	PaginationRequestDTO
}

// User output structure
type UserResponseDTO struct {
	UserUUID        uuid.UUID          `json:"user_id"`
	Username        string             `json:"username"`
	Fullname        string             `json:"fullname"`
	Email           string             `json:"email"`
	Phone           string             `json:"phone"`
	IsEmailVerified bool               `json:"is_email_verified"`
	IsPhoneVerified bool               `json:"is_phone_verified"`
	PhoneVerifiedAt *time.Time         `json:"phone_verified_at,omitempty"`
	Status          string             `json:"status"`
	Metadata        datatypes.JSON     `json:"metadata"`
	LastLoginAt     *time.Time         `json:"last_login_at,omitempty"`
	LoginCount      int                `json:"login_count,omitempty"`
	EmailVerifiedAt *time.Time         `json:"email_verified_at,omitempty"`
	ExternalID      *string            `json:"external_id,omitempty"`
	Tenant          *TenantResponseDTO `json:"tenant,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	// DeletedAt is set only on a soft-deleted user (listed with deleted=true).
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	// Set while a self-service deletion is pending; the account is erased at
	// deletion_scheduled_for unless the user or an admin cancels (D1).
	DeletionRequestedAt  *time.Time `json:"deletion_requested_at,omitempty"`
	DeletionScheduledFor *time.Time `json:"deletion_scheduled_for,omitempty"`
}

type UserIdentityResponseDTO struct {
	UserIdentityUUID uuid.UUID      `json:"user_identity_id"`
	Provider         string         `json:"provider"`
	Sub              string         `json:"sub"`
	Metadata         datatypes.JSON `json:"metadata"`
	// The provider that issued this identity, replacing the former `client`
	// field. An identity is not scoped to one application — every client
	// connected to this provider can authenticate with it.
	IdentityProviderUUID *uuid.UUID `json:"identity_provider_id,omitempty"`
	IdentityProviderName string     `json:"identity_provider_name,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type UserMFAResponseDTO struct {
	IsTOTPEnabled     bool `json:"is_totp_enabled"`
	IsWebAuthnEnabled bool `json:"is_webauthn_enabled"`
	IsSMSEnabled      bool `json:"is_sms_enabled"`
	// IsEmailOTPEnabled was read by the admin User → MFA tab but never sent, so
	// Email OTP always rendered as disabled regardless of the user's real state.
	IsEmailOTPEnabled  bool                    `json:"is_email_otp_enabled"`
	BackupCodesCount   int                     `json:"backup_codes_count"`
	WebAuthnKeys       []UserMFAWebAuthnKeyDTO `json:"webauthn_keys,omitempty"`
	FirstMFAEnrolledAt *string                 `json:"mfa_enabled_at,omitempty"`
}

type UserMFAWebAuthnKeyDTO struct {
	CredentialUUID string  `json:"credential_id"`
	Name           string  `json:"name"`
	Transport      string  `json:"transport,omitempty"`
	LastUsedAt     *string `json:"last_used_at,omitempty"`
	CreatedAt      string  `json:"created_at"`
}

// User input structures
type UserCreateRequestDTO struct {
	Username string         `json:"username"`
	Email    *string        `json:"email,omitempty"`
	Phone    *string        `json:"phone,omitempty"`
	Password string         `json:"password"`
	Status   string         `json:"status"`
	Metadata datatypes.JSON `json:"metadata,omitempty"`
}

type UserUpdateRequestDTO struct {
	Username string  `json:"username"`
	Email    *string `json:"email,omitempty"`
	Phone    *string `json:"phone,omitempty"`
	// Status is unchanged when absent, so an edit of another field cannot undo a
	// suspension made after the caller read the user (IAM-046).
	Status   string         `json:"status,omitempty"`
	Metadata datatypes.JSON `json:"metadata,omitempty"`
}

type UserSetStatusRequestDTO struct {
	Status string `json:"status"`
}

// UserSetPasswordRequestDTO is the admin request to set a user's password.
//
// Like ChangePasswordDTO it declares no length or composition rules: those
// belong to the tenant's password policy, and duplicating them here is how the
// two drift apart. Temporary marks the credential one-time — the user must
// choose their own on next login and the temp-password expiry clock starts.
type UserSetPasswordRequestDTO struct {
	Password  string `json:"password"`
	Temporary bool   `json:"temporary"`
}

// UserSetPasswordResponseDTO reports what the set actually did, so the console
// can tell the operator rather than leaving them to assume.
type UserSetPasswordResponseDTO struct {
	Temporary           bool `json:"temporary"`
	ForcePasswordChange bool `json:"force_password_change"`
	// SessionsRevoked is always true: an administrative password set is the
	// remedy for a suspected compromise, so it never spares a live credential.
	SessionsRevoked bool `json:"sessions_revoked"`
}

// UserLinkIdentityRequestDTO is the admin request to attach an existing external
// identity to a user. Sub is the subject identifier the upstream provider issues
// for that person.
type UserLinkIdentityRequestDTO struct {
	IdentityProviderUUID string `json:"identity_provider_id"`
	Sub                  string `json:"sub"`
}

type UserAssignRolesRequestDTO struct {
	RoleUUIDs []uuid.UUID `json:"role_ids"`
}

// User filter structure
type UserFilterDTO struct {
	Search     *string  `json:"search,omitempty"`
	Username   *string  `json:"username,omitempty"`
	Email      *string  `json:"email,omitempty"`
	Phone      *string  `json:"phone,omitempty"`
	Fullname   *string  `json:"fullname,omitempty"`
	Status     []string `json:"status,omitempty"`
	TenantUUID *string  `json:"tenant_id,omitempty"`
	RoleUUID   *string  `json:"role_id,omitempty"`
	ClientUUID *string  `json:"client_id,omitempty"`
	Deleted    bool     `json:"deleted,omitempty"`

	// Pagination and sorting
	PaginationRequestDTO
}

// Validate validates the user filter DTO.
// User role filter structure
type UserRoleFilterDTO struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`

	// Pagination and sorting
	PaginationRequestDTO
}

// User identity filter structure
type UserIdentityFilterDTO struct {
	Provider *string `json:"provider,omitempty"`

	// Pagination and sorting
	PaginationRequestDTO
}

type UserSettingRequestDTO struct {
	Timezone          *string `json:"timezone,omitempty"`
	PreferredLanguage *string `json:"preferred_language,omitempty"`
	Locale            *string `json:"locale,omitempty"`
}

type UserSettingResponseDTO struct {
	UserSettingUUID   string    `json:"user_setting_id"`
	Timezone          *string   `json:"timezone,omitempty"`
	PreferredLanguage *string   `json:"preferred_language,omitempty"`
	Locale            *string   `json:"locale,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type LoginResponseDTO struct {
	AccessToken           string  `json:"access_token"`
	IDToken               string  `json:"id_token"`
	RefreshToken          string  `json:"refresh_token,omitempty"`
	ExpiresIn             int64   `json:"expires_in"`
	TokenType             string  `json:"token_type"`
	IssuedAt              int64   `json:"issued_at"`
	RequirePasswordChange bool    `json:"require_password_change,omitempty"`
	SessionID             *string `json:"session_id,omitempty"`
	// Tenant cookie policy for cookie delivery, read by cookie.SetAuthCookies;
	// never serialized.
	CookieSecure            *bool  `json:"-"`
	CookieHTTPOnly          *bool  `json:"-"`
	CookieSameSite          string `json:"-"`
	RefreshTokenMaxAge      int    `json:"-"`
	AccessTokenCookieMaxAge int64  `json:"-"`
}

type SessionDataResult struct {
	SessionID string `json:"session_id"`
	// IsCurrent marks the session this request arrived on.
	IsCurrent         bool       `json:"is_current"`
	IPAddress         *string    `json:"ip_address,omitempty"`
	UserAgent         *string    `json:"user_agent,omitempty"`
	LastUsedAt        *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
	AbsoluteExpiresAt *time.Time `json:"absolute_expires_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type TenantResponseDTO struct {
	TenantUUID  uuid.UUID      `json:"tenant_id"`
	Name        string         `json:"name"`
	DisplayName string         `json:"display_name"`
	Description string         `json:"description"`
	Identifier  string         `json:"identifier"`
	Status      string         `json:"status"`
	IsSystem    bool           `json:"is_system"`
	Metadata    datatypes.JSON `json:"metadata"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type RoleResponseDTO struct {
	RoleUUID    uuid.UUID `json:"role_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsDefault   bool      `json:"is_default"`
	IsSystem    bool      `json:"is_system"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ClientResponseDTO struct {
	ClientUUID  uuid.UUID `json:"client_id"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	ClientType  string    `json:"client_type"`
	Domain      *string   `json:"domain,omitempty"`
	Status      string    `json:"status"`
	IsDefault   bool      `json:"is_default"`
	IsSystem    bool      `json:"is_system"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
