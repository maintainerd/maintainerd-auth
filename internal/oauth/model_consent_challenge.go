package oauth

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// OAuthConsentChallenge represents a pending consent challenge. Created when
// the authorization endpoint determines that the user must approve scopes.
// The frontend retrieves the challenge details, displays them, and submits
// the user's decision. Challenges are short-lived (10 minutes).
type OAuthConsentChallenge struct {
	OAuthConsentChallengeID   int64          `gorm:"column:oauth_consent_challenge_id;primaryKey;autoIncrement"`
	OAuthConsentChallengeUUID uuid.UUID      `gorm:"column:oauth_consent_challenge_uuid;type:uuid;uniqueIndex;not null"`
	ClientID                  int64          `gorm:"column:client_id;not null"`
	UserID                    int64          `gorm:"column:user_id;not null"`
	TenantID                  int64          `gorm:"column:tenant_id;not null"`
	RedirectURI               string         `gorm:"column:redirect_uri;not null"`
	Scope                     pq.StringArray `gorm:"column:scope;type:text[];not null;default:'{}'"`
	State                     *string        `gorm:"column:state"`
	Nonce                     *string        `gorm:"column:nonce"`
	CodeChallenge             string         `gorm:"column:code_challenge;not null"`
	CodeChallengeMethod       string         `gorm:"column:code_challenge_method;not null;default:'S256'"`
	ResponseType              string         `gorm:"column:response_type;not null;default:'code'"`
	// Audience is the registered API identifier the authorize request named
	// (RFC 8707), already validated against client_apis. It rides the consent
	// round-trip onto the issued code so the exchange mints `aud` for that API.
	Audience *string `gorm:"column:audience"`
	// DPoPJKT is the request's dpop_jkt, copied to the code (RFC 9449 §10).
	DPoPJKT   *string   `gorm:"column:dpop_jkt"`
	ExpiresAt time.Time `gorm:"column:expires_at;not null"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime;not null"`

	// Relationships
	Client *Client `gorm:"foreignKey:ClientID;references:ClientID"`
}

// TableName returns the database table name for GORM.
func (OAuthConsentChallenge) TableName() string {
	return "oauth_consent_challenges"
}

// BeforeCreate generates a UUID if one is not already set.
func (o *OAuthConsentChallenge) BeforeCreate(_ *gorm.DB) error {
	if o.OAuthConsentChallengeUUID == uuid.Nil {
		o.OAuthConsentChallengeUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}

// IsExpired returns true if the consent challenge has passed its expiry time.
func (o *OAuthConsentChallenge) IsExpired(now time.Time) bool {
	return now.After(o.ExpiresAt)
}
