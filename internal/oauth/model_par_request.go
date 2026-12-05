package oauth

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// OAuthPARRequest stores a Pushed Authorization Request (RFC 9126). The client
// POSTs its full authorization request here first and receives back a
// request_uri. That URI is then passed to the /oauth/authorize endpoint instead
// of the individual parameters, reducing URI length and enabling confidential
// transmission of request details.
type OAuthPARRequest struct {
	OAuthPARRequestID   int64          `gorm:"column:oauth_par_request_id;primaryKey;autoIncrement"`
	OAuthPARRequestUUID uuid.UUID      `gorm:"column:oauth_par_request_uuid;type:uuid;uniqueIndex;not null"`
	RequestURIHash      string         `gorm:"column:request_uri_hash;uniqueIndex;not null"`
	ClientID            int64          `gorm:"column:client_id;not null"`
	TenantID            int64          `gorm:"column:tenant_id;not null"`
	ResponseType        string         `gorm:"column:response_type;not null;default:'code'"`
	RedirectURI         string         `gorm:"column:redirect_uri;not null"`
	Scope               pq.StringArray `gorm:"column:scope;type:text[];not null;default:'{}'"`
	State               *string        `gorm:"column:state"`
	Nonce               *string        `gorm:"column:nonce"`
	CodeChallenge       string         `gorm:"column:code_challenge;not null"`
	CodeChallengeMethod string         `gorm:"column:code_challenge_method;not null;default:'S256'"`
	// Audience is the API identifier resolved from the pushed audience/resource.
	Audience *string `gorm:"column:audience"`
	// ExtraParams holds the optional authorize parameters (prompt, max_age,
	// acr_values, login_hint, ui_locales, idp_hint, screen_hint) so /authorize
	// gets them back when the pushed request replaces its query (OAU-018).
	ExtraParams map[string]string `gorm:"column:extra_params;serializer:json"`
	Used        bool              `gorm:"column:used;not null;default:false"`
	ExpiresAt   time.Time         `gorm:"column:expires_at;not null"`
	CreatedAt   time.Time         `gorm:"column:created_at;autoCreateTime;not null"`

	// Relationships
	Client *Client `gorm:"foreignKey:ClientID;references:ClientID"`
}

func (OAuthPARRequest) TableName() string {
	return "oauth_par_requests"
}

func (o *OAuthPARRequest) BeforeCreate(_ *gorm.DB) error {
	if o.OAuthPARRequestUUID == uuid.Nil {
		o.OAuthPARRequestUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}

func (o *OAuthPARRequest) IsExpired(now time.Time) bool {
	return now.After(o.ExpiresAt)
}
