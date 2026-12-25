package oauth

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// OAuthAuthorizationCode represents a pending or consumed authorization code.
// Codes are short-lived (10 minutes), single-use, and bound to a PKCE
// code_challenge for protection against interception attacks.
type OAuthAuthorizationCode struct {
	OAuthAuthorizationCodeID   int64          `gorm:"column:oauth_authorization_code_id;primaryKey;autoIncrement"`
	OAuthAuthorizationCodeUUID uuid.UUID      `gorm:"column:oauth_authorization_code_uuid;type:uuid;uniqueIndex;not null"`
	CodeHash                   string         `gorm:"column:code_hash;uniqueIndex;not null"`
	ClientID                   int64          `gorm:"column:client_id;not null"`
	UserID                     int64          `gorm:"column:user_id;index:idx_oauth_auth_codes_user_id;not null"`
	TenantID                   int64          `gorm:"column:tenant_id;not null"`
	RedirectURI                string         `gorm:"column:redirect_uri;not null"`
	Scope                      pq.StringArray `gorm:"column:scope;type:text[];not null;default:'{}'"`
	State                      *string        `gorm:"column:state"`
	Nonce                      *string        `gorm:"column:nonce"`
	CodeChallenge              string         `gorm:"column:code_challenge;not null"`
	CodeChallengeMethod        string         `gorm:"column:code_challenge_method;not null;default:'S256'"`
	// Audience is the registered API identifier the client asked the eventual
	// access token to be addressed to (RFC 8707), already validated against
	// client_apis at authorize time. The token exchange honors it when minting
	// `aud` — the token REQUEST carries no audience in the Auth0-style SPA flow,
	// so without this binding the exchange fell back to aud = the client's own
	// identifier and every audience-checking resource server rejected the token.
	Audience *string `gorm:"column:audience"`
	// DPoPJKT is the only DPoP key the code may be redeemed with (RFC 9449 §10).
	DPoPJKT *string `gorm:"column:dpop_jkt"`
	// UserSessionUUID is the browser session this code was authorized from. It
	// rides through token exchange to become the `sid` claim, which is what lets
	// logout revoke exactly one session instead of all of them.
	UserSessionUUID *uuid.UUID `gorm:"column:user_session_uuid;type:uuid"`
	Used            bool       `gorm:"column:used;not null;default:false"`
	UsedAt          *time.Time `gorm:"column:used_at"`
	ExpiresAt       time.Time  `gorm:"column:expires_at;not null"`
	CreatedAt       time.Time  `gorm:"column:created_at;autoCreateTime;not null"`

	// Relationships
	Client *Client `gorm:"foreignKey:ClientID;references:ClientID"`
}

// TableName returns the database table name for GORM.
func (OAuthAuthorizationCode) TableName() string {
	return "oauth_authorization_codes"
}

// BeforeCreate generates a UUID if one is not already set.
func (o *OAuthAuthorizationCode) BeforeCreate(_ *gorm.DB) error {
	if o.OAuthAuthorizationCodeUUID == uuid.Nil {
		o.OAuthAuthorizationCodeUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}

// IsExpired returns true if the authorization code has passed its expiry time.
func (o *OAuthAuthorizationCode) IsExpired(now time.Time) bool {
	return now.After(o.ExpiresAt)
}
