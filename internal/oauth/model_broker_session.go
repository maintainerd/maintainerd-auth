package oauth

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// OAuthBrokerSession correlates the two OAuth2 legs of a brokered login: the
// downstream app's request to /oauth/authorize (OAuth #1) and maintainerd's own
// request to the upstream identity provider (OAuth #2). It stores the original
// app request so it can be resumed after the provider callback, plus the
// per-attempt state and PKCE verifier used against the provider. Rows are
// single-use (ConsumedAt) and short-lived (ExpiresAt).
type OAuthBrokerSession struct {
	OAuthBrokerSessionID       int64     `gorm:"column:oauth_broker_session_id;primaryKey;autoIncrement"`
	OAuthBrokerSessionUUID     uuid.UUID `gorm:"column:oauth_broker_session_uuid;type:uuid;uniqueIndex;not null"`
	TenantID                   int64     `gorm:"column:tenant_id;not null"`
	ClientID                   int64     `gorm:"column:client_id;not null"`
	IdentityProviderID         int64     `gorm:"column:identity_provider_id;not null"`
	IdentityProviderIdentifier string    `gorm:"column:identity_provider_identifier;not null"`

	// Purpose discriminates brokered sign-in from account linking. The two
	// share this table but must never be interchangeable — see the migration.
	Purpose string `gorm:"column:purpose;not null;default:login"`
	// UserID is set only for BrokerPurposeLink, binding the request to the
	// account that started it. This is the account-linking CSRF defence: the
	// callback can only attach an identity to the user recorded here.
	UserID *int64 `gorm:"column:user_id"`

	// Original OAuth #1 (app → maintainerd) request, resumed after OAuth #2.
	AppRedirectURI         *string        `gorm:"column:app_redirect_uri"` // NULL on link rows (chk_oauth_broker_sessions_purpose_shape)
	AppState               *string        `gorm:"column:app_state"`
	AppScope               pq.StringArray `gorm:"column:app_scope;type:text[]"`
	AppNonce               *string        `gorm:"column:app_nonce"`
	AppCodeChallenge       *string        `gorm:"column:app_code_challenge"`
	AppCodeChallengeMethod *string        `gorm:"column:app_code_challenge_method"`
	// AppAudience is the API identifier resolved from the authorize request's
	// audience/resource, so the code issued on the callback is for that API.
	AppAudience *string `gorm:"column:app_audience"`
	// AppDPoPJKT is the app's dpop_jkt, copied to the code (RFC 9449 §10).
	AppDPoPJKT *string `gorm:"column:app_dpop_jkt"`
	// AppACRValues is the app's acr_values, carried to the callback (OAU-006).
	AppACRValues *string `gorm:"column:app_acr_values"`
	// AppPrompt is the app's prompt, so prompt=consent survives the broker leg (OAU-006).
	AppPrompt *string `gorm:"column:app_prompt"`
	// BrowserBindingHash is the SHA-256 of the binding cookie set at
	// StartBroker; an account-link request this sign-in raises inherits it.
	BrowserBindingHash *string `gorm:"column:browser_binding_hash"`

	// OAuth #2 (maintainerd → provider) correlation.
	IdpState        string  `gorm:"column:idp_state;uniqueIndex;not null"`
	IdpPKCEVerifier string  `gorm:"column:idp_pkce_verifier;not null"`
	IdpNonce        *string `gorm:"column:idp_nonce"`

	ExpiresAt  time.Time  `gorm:"column:expires_at;not null"`
	ConsumedAt *time.Time `gorm:"column:consumed_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;autoCreateTime;not null"`
}

func (OAuthBrokerSession) TableName() string {
	return "oauth_broker_sessions"
}

func (o *OAuthBrokerSession) BeforeCreate(_ *gorm.DB) error {
	if o.Purpose == "" {
		o.Purpose = BrokerPurposeLogin
	}
	if o.OAuthBrokerSessionUUID == uuid.Nil {
		o.OAuthBrokerSessionUUID = uuid.Must(uuid.NewV7())
	}
	return nil
}

// IsExpired reports whether the broker session has passed its expiry.
// Broker session purposes.
const (
	BrokerPurposeLogin = "login"
	BrokerPurposeLink  = "link"
)

func (o *OAuthBrokerSession) IsExpired() bool {
	return time.Now().After(o.ExpiresAt)
}

// IsConsumed reports whether the broker session has already been used.
func (o *OAuthBrokerSession) IsConsumed() bool {
	return o.ConsumedAt != nil
}
