package client

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const (
	TokenAuthMethodSecretBasic             = "client_secret_basic"
	TokenAuthMethodSecretPost              = "client_secret_post"
	TokenAuthMethodNone                    = "none"
	TokenAuthMethodPrivateKeyJWT           = "private_key_jwt" // #nosec G101 -- a protocol identifier or name, not a credential
	TokenAuthMethodClientSecretJWT         = "client_secret_jwt"
	TokenAuthMethodTLSClientAuth           = "tls_client_auth"             // #nosec G101 -- a protocol identifier or name, not a credential
	TokenAuthMethodSelfSignedTLSClientAuth = "self_signed_tls_client_auth" // #nosec G101 -- a protocol identifier or name, not a credential
)

type Branding struct {
	BrandingID   int64          `gorm:"column:branding_id;primaryKey"`
	BrandingUUID uuid.UUID      `gorm:"column:branding_uuid"`
	TenantID     int64          `gorm:"column:tenant_id"`
	Name         string         `gorm:"column:name"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (Branding) TableName() string { return "branding" }

// OAuth grant type constants.
const (
	GrantTypeAuthorizationCode = "authorization_code"
	GrantTypeCIBA              = "urn:openid:params:grant-type:ciba"
	GrantTypeClientCredentials = "client_credentials"
	GrantTypeRefreshToken      = "refresh_token"
)

// OAuth response type constants.
const (
	ResponseTypeCode = "code"
)

// Client represents an OAuth2/OIDC downstream relying-party application (SPA,
// traditional web, mobile/native, or M2M) registered under a tenant. The OAuth
// columns describe how the application authenticates to and obtains tokens from
// this authorization server. External provider credentials are not stored here;
// they live in dedicated identity_providers columns (provider_client_id,
// provider_client_secret_encrypted) and are enabled per client through
// client_identity_providers.
//
// Field groups mirror the clients migration: identity & ownership, descriptive,
// secret storage, config & lifecycle, OAuth core, token lifetime, security
// overrides, advanced client auth, claims, and audit.
type Client struct {
	// Identity & ownership
	ClientID   int64     `gorm:"column:client_id;primaryKey"`
	ClientUUID uuid.UUID `gorm:"column:client_uuid"`
	TenantID   int64     `gorm:"column:tenant_id;not null"`
	ServiceID  *int64    `gorm:"column:service_id"`
	// Service is the bound service, when this client acts as one. Preloaded only
	// where a response needs to render the binding; nil otherwise.
	Service *boundService `gorm:"foreignKey:ServiceID;references:ServiceID"`

	// Legacy read projection for callers that have not migrated to
	// ConnectedProviders yet. This is populated from client_identity_providers,
	// not persisted on clients.
	IdentityProviderID int64             `gorm:"-"`
	IdentityProvider   *IdentityProvider `gorm:"-"`

	// Descriptive
	Name        string  `gorm:"column:name"`
	DisplayName string  `gorm:"column:display_name"`
	ClientType  string  `gorm:"column:client_type"`
	Domain      *string `gorm:"column:domain"`
	Identifier  *string `gorm:"column:identifier"`

	// Secret storage (nullable — public clients carry no secret)
	SecretHash              *string    `gorm:"column:secret_hash"`
	SecretEncrypted         *string    `gorm:"column:secret_encrypted"`
	PreviousSecretHash      *string    `gorm:"column:previous_secret_hash"`
	PreviousSecretEncrypted *string    `gorm:"column:previous_secret_encrypted"`
	PreviousSecretExpiresAt *time.Time `gorm:"column:previous_secret_expires_at"`

	// Free-form config blob + lifecycle
	Config     datatypes.JSON `gorm:"column:config;type:jsonb;not null;default:'{}'"`
	Status     string         `gorm:"column:status;not null;default:'inactive'"`
	IsDefault  bool           `gorm:"column:is_default;not null;default:false"`
	IsSystem   bool           `gorm:"column:is_system;not null;default:false"`
	BrandingID *int64         `gorm:"column:branding_id"`
	// AllowRegistration: pointer for the same reason as RequirePKCE below — a
	// non-pointer bool with a `default:` tag makes an explicit false
	// indistinguishable from "unset", and GORM omits zero values for defaulted
	// fields on INSERT, so the DB default (TRUE) would silently win and
	// self-registration would stay enabled on a client the operator locked down.
	AllowRegistration *bool `gorm:"column:allow_registration;not null;default:true"`
	// AllowMagicLink: pointer for the same reason as AllowRegistration. Default
	// FALSE — passwordless email sign-in is opt-in per client.
	AllowMagicLink *bool `gorm:"column:allow_magic_link;not null;default:false"`

	// OIDC Session Management (RP-Initiated / Back-Channel Logout)
	BackchannelLogoutURI             *string `gorm:"column:backchannel_logout_uri"`
	FrontchannelLogoutURI            *string `gorm:"column:frontchannel_logout_uri"`
	BackchannelLogoutSessionRequired bool    `gorm:"column:backchannel_logout_session_required;not null;default:false"`

	// DPoP (RFC 9449): require tokens bound to client key pair
	DPoPRequired bool `gorm:"column:dpop_required;not null;default:false"`

	// RegisteredVia is "console" (an operator) or "dcr" (RFC 7591 dynamic
	// registration). Set by the database default and the DCR path only.
	RegisteredVia string `gorm:"column:registered_via;->"`
	// The application's own logo: an uploaded picture or a link. An operator sets
	// it (UIX-386), or a DCR client registers it (RFC 7591 §2).
	LogoURI *string `gorm:"column:logo_uri"`
	// Privacy policy and terms links a DCR client registered about itself
	// (UIX-109). Written by the DCR path only.
	PolicyURI *string `gorm:"column:policy_uri;->"`
	TOSURI    *string `gorm:"column:tos_uri;->"`

	// OAuth 2.0 core
	TokenEndpointAuthMethod string         `gorm:"column:token_endpoint_auth_method;default:'client_secret_basic'"`
	GrantTypes              pq.StringArray `gorm:"column:grant_types;type:text[];default:'{authorization_code}'"`
	ResponseTypes           pq.StringArray `gorm:"column:response_types;type:text[];default:'{code}'"`
	// RequireConsent: pointer for the same reason as RequirePKCE below. As a
	// non-pointer bool this silently forced a consent screen onto the seeded
	// first-party console and identity clients, which set it to false.
	RequireConsent *bool `gorm:"column:require_consent;default:true"`
	// RequirePKCE: pointer so an explicit false is distinguishable from "unset"
	// (unset → DB default TRUE). PKCE is mandatory for public clients.
	RequirePKCE   *bool          `gorm:"column:require_pkce;default:true"`
	AllowedScopes pq.StringArray `gorm:"column:allowed_scopes;type:text[];default:'{}'"`

	// Token lifetime overrides (seconds). nil = inherit tenant token_config.
	AccessTokenTTL  *int `gorm:"column:access_token_ttl"`
	RefreshTokenTTL *int `gorm:"column:refresh_token_ttl"`

	// Security overrides — runtime enforcement only, tighten-only.
	// nil = inherit the tenant security_settings default.
	RequiredACR            *string `gorm:"column:required_acr"`             // MFA/step-up: "1" pwd, "2" step-up
	SessionIdleTimeout     *int    `gorm:"column:session_idle_timeout"`     // sliding idle window (seconds)
	SessionAbsoluteTimeout *int    `gorm:"column:session_absolute_timeout"` // hard session cap (seconds)

	// IDTokenSignedResponseAlg is the OIDC Registration alg for this client's
	// ID tokens (RS256 or PS256). nil = the tenant's token signing_algorithm.
	IDTokenSignedResponseAlg *string `gorm:"column:id_token_signed_response_alg"`

	// JWT client auth (RFC 7523)
	JWKS    datatypes.JSON `gorm:"column:jwks;type:jsonb"`
	JWKSUri *string        `gorm:"column:jwks_uri"`

	// mTLS client auth (RFC 8705) — SHA-256 fingerprint of the expected certificate
	MTLSBoundCertThumbprint *string `gorm:"column:mtls_bound_cert_thumbprint"`

	// Scope-to-claim mapping: overrides default OIDC scope → claims table per client.
	// Stored as {"scope": ["claim1", "claim2"]}.
	ScopeClaimMappings datatypes.JSON `gorm:"column:scope_claim_mappings;type:jsonb"`

	// ClaimMappers: static or metadata-derived extra claims injected into tokens.
	// Stored as {"claim_name": "static_value"}.
	ClaimMappers datatypes.JSON `gorm:"column:claim_mappers;type:jsonb"`

	// Audit
	CreatedBy *int64         `gorm:"column:created_by"`
	UpdatedBy *int64         `gorm:"column:updated_by"`
	CreatedAt time.Time      `gorm:"column:created_at;not null;autoCreateTime"`
	UpdatedAt time.Time      `gorm:"column:updated_at;not null;autoUpdateTime"`
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`

	// Relationships
	Tenant             *Tenant                   `gorm:"foreignKey:TenantID;references:TenantID"`
	Branding           *Branding                 `gorm:"foreignKey:BrandingID;references:BrandingID"`
	ConnectedProviders *[]ClientIdentityProvider `gorm:"foreignKey:ClientID;references:ClientID"`
	ClientURIs         *[]ClientURI              `gorm:"foreignKey:ClientID;references:ClientID"`
	ClientAPIs         *[]ClientAPI              `gorm:"foreignKey:ClientID;references:ClientID"`
}

func (Client) TableName() string {
	return "clients"
}

func (ac *Client) BeforeCreate(tx *gorm.DB) (err error) {
	if ac.ClientUUID == uuid.Nil {
		ac.ClientUUID = uuid.Must(uuid.NewV7())
	}
	if ac.GrantTypes == nil {
		ac.GrantTypes = pq.StringArray{"authorization_code"}
	}
	if ac.ResponseTypes == nil {
		ac.ResponseTypes = pq.StringArray{"code"}
	}
	if ac.AllowedScopes == nil {
		ac.AllowedScopes = pq.StringArray{}
	}
	return
}

// DefaultConnectedIdentityProvider returns the identity provider this client
// authenticates against: the one flagged default among its ENABLED
// client_identity_providers connections, else the first enabled connection.
//
// Identities belong to a provider rather than to a client (migration 030), so
// every path that creates or resolves an identity for a client has to come
// through here. Returns nil when the caller did not preload ConnectedProviders
// — an unpopulated relation is indistinguishable from "no connections", so
// callers must treat nil as "cannot proceed", never as a default.
func (c *Client) DefaultConnectedIdentityProvider() *IdentityProvider {
	if c == nil {
		return nil
	}
	if c.IdentityProvider != nil {
		return c.IdentityProvider
	}
	if c.ConnectedProviders == nil {
		return nil
	}
	var first, def *IdentityProvider
	for i := range *c.ConnectedProviders {
		conn := &(*c.ConnectedProviders)[i]
		if (conn.Enabled != nil && !*conn.Enabled) || conn.IdentityProvider == nil {
			continue
		}
		// The built-in provider wins outright. Callers use this to file a
		// password identity, and those must land under the same provider the
		// login path resolves (connectedSystemIdentityProviderID) — otherwise
		// the account's `sub` moves the first time both identities exist, and
		// the "cannot unlink your built-in identity" guard stops matching.
		if conn.IdentityProvider.IsSystem {
			return conn.IdentityProvider
		}
		if first == nil {
			first = conn.IdentityProvider
		}
		if conn.IsDefault && def == nil {
			def = conn.IdentityProvider
		}
	}
	if def != nil {
		return def
	}
	return first
}

// DefaultConnectedIdentityProviderID is DefaultConnectedIdentityProvider's id,
// or 0 when the client has no usable connection.
func (c *Client) DefaultConnectedIdentityProviderID() int64 {
	if c == nil {
		return 0
	}
	if c.IdentityProviderID > 0 {
		return c.IdentityProviderID
	}
	if idp := c.DefaultConnectedIdentityProvider(); idp != nil {
		return idp.IdentityProviderID
	}
	return 0
}
