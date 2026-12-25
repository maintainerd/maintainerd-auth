package oauth

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

type OAuthAuthorizeRequest struct {
	OAuthAuthorizeRequestID   int64          `gorm:"column:oauth_authorize_request_id;primaryKey;autoIncrement"`
	OAuthAuthorizeRequestUUID uuid.UUID      `gorm:"column:oauth_authorize_request_uuid;type:uuid;uniqueIndex;not null"`
	ClientID                  int64          `gorm:"column:client_id;not null"`
	TenantID                  int64          `gorm:"column:tenant_id;not null"`
	RedirectURI               string         `gorm:"column:redirect_uri;not null"`
	Scope                     pq.StringArray `gorm:"column:scope;type:text[]"`
	State                     *string        `gorm:"column:state"`
	Nonce                     *string        `gorm:"column:nonce"`
	ResponseType              string         `gorm:"column:response_type;not null"`
	CodeChallenge             *string        `gorm:"column:code_challenge"`
	CodeChallengeMethod       *string        `gorm:"column:code_challenge_method"`
	BindingHash               *string        `gorm:"column:binding_hash"`
	// Audience is the registered API identifier the authorize request named
	// (RFC 8707), already validated against client_apis. The broker leg round-
	// trips through an external IdP, so it must survive here to reach the code.
	Audience *string `gorm:"column:audience"`
	// DPoPJKT is the request's dpop_jkt, copied to the code (RFC 9449 §10).
	DPoPJKT    *string `gorm:"column:dpop_jkt"`
	ScreenHint *string `gorm:"column:screen_hint"`
	// Prompt is the request's OIDC prompt: login/select_account make
	// ContinueAuthorize require a login newer than the request (OAU-014).
	Prompt *string `gorm:"column:prompt"`
	// ACRValues and MaxAge are the request's OIDC acr_values and max_age; a
	// resumed request enforces them against the session that finishes it
	// (UIX-103).
	ACRValues          *string        `gorm:"column:acr_values"`
	MaxAge             *int64         `gorm:"column:max_age"`
	RegistrationFlowID *int64         `gorm:"column:registration_flow_id"`
	Status             string         `gorm:"column:status;not null;default:pending"`
	ExpiresAt          time.Time      `gorm:"column:expires_at;not null"`
	ConsumedAt         *time.Time     `gorm:"column:consumed_at"`
	CreatedAt          time.Time      `gorm:"column:created_at;autoCreateTime;not null"`
	UpdatedAt          time.Time      `gorm:"column:updated_at;autoUpdateTime;not null"`
	DeletedAt          gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

func (OAuthAuthorizeRequest) TableName() string {
	return "oauth_authorize_requests"
}

func (r *OAuthAuthorizeRequest) BeforeCreate(_ *gorm.DB) error {
	if r.OAuthAuthorizeRequestUUID == uuid.Nil {
		r.OAuthAuthorizeRequestUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}

func (r *OAuthAuthorizeRequest) IsExpired(now time.Time) bool {
	return now.After(r.ExpiresAt)
}

func (r *OAuthAuthorizeRequest) IsConsumed() bool {
	return r.ConsumedAt != nil
}
