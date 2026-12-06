package oauth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ---------------------------------------------------------------------------
// Upstream-domain projections
//
// These structs are local projections of types owned by other domains (tenant,
// idp, client, user). They carry no json tags because they never touch the
// wire; the oauth package declares them so it does not import those domains
// directly. The composition root wires adapters that satisfy the consumer
// repository interfaces below.
// ---------------------------------------------------------------------------

type Tenant struct {
	TenantID    int64
	TenantUUID  uuid.UUID
	Name        string
	DisplayName string
	Description string
	// Identifier is the tenant slug. The tenant identifier column was dropped;
	// the DNS-safe name is now the slug. It is not a real column (gorm:"-") and
	// is populated from Name in AfterFind so downstream consumers that still read
	// the slug via Identifier keep working.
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
	DisplayName          string
	Provider             string
	ProviderType         string
	Identifier           string `gorm:"column:identifier;serializer:nullempty"`
	Status               string
	IsDefault            bool
	IsSystem             bool
	AllowRegistration    bool
	Tenant               *Tenant `gorm:"foreignKey:TenantID;references:TenantID"`
	CreatedAt            time.Time
	UpdatedAt            time.Time
	DeletedAt            gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (IdentityProvider) TableName() string { return "identity_providers" }

// ClientIdentityProvider projects the client_identity_providers join so the
// connections endpoint can list a client's enabled login providers. It carries
// no provider config/secrets.
type ClientIdentityProvider struct {
	ClientIdentityProviderID   int64             `gorm:"column:client_identity_provider_id;primaryKey"`
	ClientIdentityProviderUUID uuid.UUID         `gorm:"column:client_identity_provider_uuid"`
	TenantID                   int64             `gorm:"column:tenant_id"`
	ClientID                   int64             `gorm:"column:client_id"`
	IdentityProviderID         int64             `gorm:"column:identity_provider_id"`
	IsDefault                  bool              `gorm:"column:is_default"`
	Enabled                    bool              `gorm:"column:enabled"`
	DisplayOrder               int               `gorm:"column:display_order"`
	IdentityProvider           *IdentityProvider `gorm:"foreignKey:IdentityProviderID;references:IdentityProviderID"`
	DeletedAt                  gorm.DeletedAt    `gorm:"column:deleted_at;index"`
}

func (ClientIdentityProvider) TableName() string { return "client_identity_providers" }

type Client struct {
	ClientID                int64             `gorm:"column:client_id;primaryKey"`
	ClientUUID              uuid.UUID         `gorm:"column:client_uuid"`
	TenantID                int64             `gorm:"column:tenant_id"`
	ServiceID               *int64            `gorm:"column:service_id"`
	IdentityProviderID      int64             `gorm:"-"`
	IdentityProvider        *IdentityProvider `gorm:"-"`
	Name                    string            `gorm:"column:name"`
	DisplayName             string            `gorm:"column:display_name"`
	ClientType              string            `gorm:"column:client_type"`
	Domain                  *string           `gorm:"column:domain"`
	Identifier              *string           `gorm:"column:identifier"`
	SecretHash              *string           `gorm:"column:secret_hash"`
	SecretEncrypted         *string           `gorm:"column:secret_encrypted"`
	PreviousSecretHash      *string           `gorm:"column:previous_secret_hash"`
	PreviousSecretEncrypted *string           `gorm:"column:previous_secret_encrypted"`
	PreviousSecretExpiresAt *time.Time        `gorm:"column:previous_secret_expires_at"`
	Status                  string            `gorm:"column:status"`
	IsDefault               bool              `gorm:"column:is_default"`
	IsSystem                bool              `gorm:"column:is_system"`
	TokenEndpointAuthMethod string            `gorm:"column:token_endpoint_auth_method"`
	GrantTypes              pq.StringArray    `gorm:"column:grant_types;type:text[]"`
	ResponseTypes           pq.StringArray    `gorm:"column:response_types;type:text[]"`
	RequirePKCE             *bool             `gorm:"column:require_pkce"`
	AccessTokenTTL          *int              `gorm:"column:access_token_ttl"`
	RefreshTokenTTL         *int              `gorm:"column:refresh_token_ttl"`
	RequiredACR             *string           `gorm:"column:required_acr"`
	SessionIdleTimeout      *int              `gorm:"column:session_idle_timeout"`
	SessionAbsoluteTimeout  *int              `gorm:"column:session_absolute_timeout"`
	// IDTokenSignedResponseAlg overrides the tenant signing_algorithm for this
	// client's ID tokens (OIDC Registration, TOK-011). nil = tenant policy.
	IDTokenSignedResponseAlg *string `gorm:"column:id_token_signed_response_alg"`
	BrandingID               *int64  `gorm:"column:branding_id"`
	AllowRegistration        bool    `gorm:"column:allow_registration;not null;default:true"`
	AllowMagicLink           bool    `gorm:"column:allow_magic_link;not null;default:false"`
	RequireConsent           bool    `gorm:"column:require_consent"`
	// RegisteredVia marks a dynamically registered client ("dcr"); the
	// database defaults console-made clients to "console" (UIX-021).
	RegisteredVia string `gorm:"column:registered_via;default:console"`
	// RFC 7591 §2 metadata a DCR client registered about itself (UIX-109).
	LogoURI       *string        `gorm:"column:logo_uri"`
	PolicyURI     *string        `gorm:"column:policy_uri"`
	TOSURI        *string        `gorm:"column:tos_uri"`
	AllowedScopes pq.StringArray `gorm:"column:allowed_scopes;type:text[]"`
	ClientURIs    *[]ClientURI   `gorm:"foreignKey:ClientID;references:ClientID"`
	Tenant        *Tenant        `gorm:"foreignKey:TenantID;references:TenantID"`
	Service       *Service       `gorm:"foreignKey:ServiceID;references:ServiceID"`

	JWKS    datatypes.JSON `gorm:"column:jwks;type:jsonb"`
	JWKSUri *string        `gorm:"column:jwks_uri"`

	ScopeClaimMappings datatypes.JSON `gorm:"column:scope_claim_mappings;type:jsonb"`
	ClaimMappers       datatypes.JSON `gorm:"column:claim_mappers;type:jsonb"`

	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (Client) TableName() string { return "clients" }

type Service struct {
	ServiceID int64
	Name      string
	Status    string
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"` // soft-delete scope (DAT-004)
}

func (Service) TableName() string { return "services" }

type ClientURI struct {
	ClientURIID   int64     `gorm:"column:client_uri_id;primaryKey"`
	ClientURIUUID uuid.UUID `gorm:"column:client_uri_uuid"`
	TenantID      int64     `gorm:"column:tenant_id"`
	ClientID      int64     `gorm:"column:client_id"`
	URI           string    `gorm:"column:uri"`
	Type          string    `gorm:"column:type"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// Required: URIs are soft-deleted, and without it a removed redirect or
	// logout URI stays valid (DAT-004).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at"`
}

func (ClientURI) TableName() string { return "client_uris" }

type UserIdentity struct {
	UserIdentityID   int64     `gorm:"column:user_identity_id;primaryKey"`
	UserIdentityUUID uuid.UUID `gorm:"column:user_identity_uuid"`
	TenantID         int64     `gorm:"column:tenant_id"`
	UserID           int64     `gorm:"column:user_id"`
	// Identities belong to an identity provider, not a client — see
	// migration 030. Which clients may use one is resolved through
	// client_identity_providers.
	IdentityProviderID int64          `gorm:"column:identity_provider_id"`
	Provider           string         `gorm:"column:provider"`
	Sub                string         `gorm:"column:sub"`
	Metadata           datatypes.JSON `gorm:"column:metadata"`
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (UserIdentity) TableName() string { return "user_identities" }

// ---------------------------------------------------------------------------
// Consumer repository interfaces
// ---------------------------------------------------------------------------

// BrokerProvider holds the upstream OAuth2 authorize parameters for a brokered
// identity provider, resolved (and secret-free) by a BrokerProviderResolver.
type BrokerProvider struct {
	AuthorizationEndpoint string
	ClientID              string
	Scopes                []string
}

// BrokerProviderResolver resolves the upstream OAuth2 authorize parameters for an
// identity provider by identifier. It is satisfied by an adapter over the idp
// federation service, wired through BrokerDeps, so the oauth package never
// imports the idp domain or handles provider secrets.
type BrokerProviderResolver interface {
	ResolveBrokerProvider(ctx context.Context, idpIdentifier string) (*BrokerProvider, error)
}

// BrokerSAMLRequester returns the SAML AuthnRequest redirect for a SAML
// connection; its RelayState carries brokerState back to the broker callback
// (IDP-017). idp.FederationService satisfies it.
type BrokerSAMLRequester interface {
	BrokerSAMLRequestURL(ctx context.Context, idpIdentifier, brokerState string) (string, error)
}

// BrokerResolvedUser is the maintainerd user resolved after exchanging an
// upstream provider's authorization code.
type BrokerResolvedUser struct {
	UserID      int64
	UserUUID    uuid.UUID
	IdentitySub string
	SessionID   string
	// UpstreamSID is the provider's `sid` when the MFA step is pending (OAU-006).
	UpstreamSID string
	// Populated when a verified-email collision requires explicit confirmation.
	AccountLinkToken    string
	AccountLinkProvider string
	AccountLinkEmail    string
}

// AccountLinkVerifier checks that a confirmation token is confirmed and returns
// the linked user's ID. Satisfied by an adapter over authn.AccountLinkRequestRepository.
type AccountLinkVerifier interface {
	FindConfirmedLink(ctx context.Context, token string) (userID int64, found bool, err error)
	// ConsumeConfirmedLink marks the confirmed token used (single-use). Returns
	// true only when this call performed the transition; false = already used.
	ConsumeConfirmedLink(ctx context.Context, token string) (consumed bool, err error)
	// BindLinkToBrowser records the binding hash of the broker sign-in that
	// raised the pending link request, so only that browser can confirm it.
	BindLinkToBrowser(ctx context.Context, token, bindingHash string) error
}

// BrokerCallbackResolver resolves the maintainerd user for the broker callback
// by exchanging the upstream provider's authorization code (with PKCE),
// validating the id_token, and provisioning the user identity. mfaPending
// means the caller runs the login MFA step next, so no session is created.
type BrokerCallbackResolver interface {
	ResolveBrokerUser(ctx context.Context, idpID int64, code, pkceVerifier, nonce, redirectURI string, clientID int64, mfaPending bool) (*BrokerResolvedUser, error)
}

// BrokerMFAChallenge is the login MFA challenge issued after a federated
// sign-in of a tenant or client that requires MFA.
type BrokerMFAChallenge struct {
	Token          string
	AllowedMethods []string
	TOTPDigits     int
}

// BrokerMFAChallenger issues that challenge, bound to the app client. Satisfied
// by an adapter over the authn login service.
type BrokerMFAChallenger interface {
	FederatedMFAChallenge(ctx context.Context, userID int64, clientUUID uuid.UUID, tenantID int64, identityProviderID int64, upstreamSID string) (*BrokerMFAChallenge, error)
}

// AccessTokenMinter issues every access token this package hands out. It owns
// `iss` and `aud`; wired in internal/app (ARC-022).
type AccessTokenMinter interface {
	MintAccessToken(ctx context.Context, req jwt.AccessTokenRequest) (string, error)
}

// ClientAudienceChecker is the client domain's API-audience rule: whether target
// names an active API of tenantID linked to clientID through client_apis.
// client.ClientService satisfies it (ADR-0005).
type ClientAudienceChecker interface {
	IsClientAudience(ctx context.Context, tenantID, clientID int64, target string) (bool, error)
}

// ConsentAudiences is the audience rule plus the API name the consent screen
// shows (UIX-109). client.ClientService satisfies it.
type ConsentAudiences interface {
	ClientAudienceChecker
	APIDisplayName(ctx context.Context, tenantID int64, identifier string) (string, error)
}

// ExchangeAudiences is the audience rule plus the check that a subject token's
// aud is an API of the requester's service (RFC 8693). client.ClientService
// satisfies it.
type ExchangeAudiences interface {
	ClientAudienceChecker
	IsServiceAPI(ctx context.Context, tenantID, serviceID int64, identifiers []string) (bool, error)
}

type ClientRepository interface {
	BaseRepositoryMethods[Client]
	FindByID(ctx context.Context, id any, preloads ...string) (*Client, error)
	FindSystem(ctx context.Context) (*Client, error)
	FindByIdentifier(ctx context.Context, identifier string) (*Client, error)
	FindSystemByTenantIdentifierAndName(ctx context.Context, tenantIdentifier, name string) (*Client, error)
	FindByClientIDAndIdentityProvider(ctx context.Context, clientID, identityProviderIdentifier string) (*Client, error)
}

type ClientURIRepository interface {
	BaseRepositoryMethods[ClientURI]
}

type TenantRepository interface {
	BaseRepositoryMethods[Tenant]
	FindSystem(ctx context.Context) (*Tenant, error)
}

type UserRepository interface {
	BaseRepositoryMethods[User]
	FindByID(ctx context.Context, id any, preloads ...string) (*User, error)
	// FindByEmailAndTenantID scopes the lookup to a tenant; users are isolated
	// per tenant and no unscoped email lookup is exposed.
	FindByEmailAndTenantID(ctx context.Context, email string, tenantID int64) (*User, error)
	FindBySubAndClientID(ctx context.Context, sub, clientID string) (*User, error)
}

type UserIdentityRepository interface {
	BaseRepositoryMethods[UserIdentity]
	FindByUserIDAndClientReachable(ctx context.Context, userID, clientID int64) (*UserIdentity, error)
}

// SessionAuthContext is what a login established: when it happened and by
// which factors. authn records it on user_sessions and serves it.
type SessionAuthContext = shared.SessionAuthContext

// SessionAuthContextResolver reads the recorded authentication facts for a
// browser session. authn.SessionRecordService satisfies it (ADR-0005).
type SessionAuthContextResolver interface {
	// ResolveSessionAuthContext returns the session's recorded acr/amr/auth_time.
	// A nil result with a nil error means "no such session"; callers fall back to
	// their defaults.
	ResolveSessionAuthContext(ctx context.Context, sessionUUID uuid.UUID) (*SessionAuthContext, error)
}

// SessionEnder revokes a user's browser session rows on logout, without
// touching refresh tokens. authn.SessionRecordService satisfies it.
type SessionEnder interface {
	// EndSessions revokes the user's live session sessionUUID, or every live
	// session of the user when sessionUUID is nil.
	EndSessions(ctx context.Context, userID int64, sessionUUID *uuid.UUID, reason string) error
}

// SignupFlowFinder is the identity-provider domain's rule for a self-service
// signup link: the id of the client's active, non-system registration flow
// with that name in the tenant. idp.RegistrationFlowService satisfies it.
type SignupFlowFinder interface {
	SignupFlowID(ctx context.Context, clientID, tenantID int64, name string) (int64, bool, error)
}

// UserAudiencePermissions is the client domain's rule for the `permissions`
// claim of a user token addressed to an API. client.ClientService satisfies it.
type UserAudiencePermissions interface {
	UserPermissionNamesForAudience(ctx context.Context, userID, tenantID, clientID int64, apiAudience string) ([]string, error)
}

// TokenAudiences is the audience rule plus the user permissions on the
// audience, for the services that mint user tokens. client.ClientService
// satisfies it.
type TokenAudiences interface {
	ClientAudienceChecker
	UserAudiencePermissions
}

// ClientPermissionResolver resolves the set of permissions for a system client
// by merging both direct client_permissions and role-inherited client_roles →
// role_permissions. When audience is non-empty, only permissions belonging to
// that API audience are returned. Returns deduplicated permission names.
type ClientPermissionResolver interface {
	ResolvePermissions(ctx context.Context, clientID int64, audience string) ([]string, error)
}

// ---------------------------------------------------------------------------
// OAuth-package-owned repository interfaces
//
// These were previously declared next to their implementations. They live here
// so that other files in the oauth package can reference them without importing
// the concrete repository files, following the same consumer-interface pattern
// used for cross-domain repos above.
// ---------------------------------------------------------------------------

// SigningKeyRepository manages asymmetric key pairs used for token signing.
type SigningKeyRepository interface {
	FindActiveByTenantID(ctx context.Context, tenantID int64) ([]SigningKey, error)
	FindByKID(ctx context.Context, kid string) (*SigningKey, error)
	Create(ctx context.Context, key *SigningKey) error
	RetireByKID(ctx context.Context, kid string) error
	MarkCompromised(ctx context.Context, kid string) error
}

// OAuthTokenRevocationRepository stores revoked token JTIs for introspection checks.
type OAuthTokenRevocationRepository interface {
	Revoke(ctx context.Context, revocation *OAuthTokenRevocation) error
	IsRevoked(ctx context.Context, tenantID int64, jti string) (bool, error)
	// IsRevokedByJTI checks revocation by JTI alone, without a tenant filter.
	// Used by the JWT bearer middleware where tenant context is not yet available.
	IsRevokedByJTI(ctx context.Context, jti string) (bool, error)
	DeleteExpired(ctx context.Context) (int64, error)
}

// OAuthTokenExchangeRepository records RFC 8693 token exchange events for audit.
type OAuthTokenExchangeRepository interface {
	Record(ctx context.Context, exchange *OAuthTokenExchange) error
}

// OAuthDPoPNonceRepository persists server-issued DPoP nonces (RFC 9449 §8).
type OAuthDPoPNonceRepository interface {
	// SaveNonce persists a freshly issued nonce for a client with a TTL.
	SaveNonce(ctx context.Context, tenantID, clientID int64, nonce string, expiresAt time.Time) error
	// ConsumeNonce atomically validates and marks a nonce used. Returns ok=false
	// when the nonce is unknown, already used, or expired.
	ConsumeNonce(ctx context.Context, nonce string) (ok bool, err error)
	// DeleteExpired removes expired nonces (cleanup worker). Returns rows deleted.
	DeleteExpired(ctx context.Context) (int64, error)
}

// DPoPRequirement is the resolved DPoP configuration for a token-endpoint client.
type DPoPRequirement struct {
	Required         bool
	TenantID         int64
	InternalClientID int64
}

// DPoPRequirementResolver resolves whether a client (by presented client_id /
// identifier) requires DPoP, for the token endpoint's nonce gate (RFC 9449 §8).
// It is satisfied by an app adapter over the clients table so the oauth handler
// does not resolve the client inline. ok=false means the client could not be
// resolved — the normal token flow then reports the auth error.
type DPoPRequirementResolver interface {
	ResolveDPoPRequirement(ctx context.Context, clientID string) (requirement DPoPRequirement, ok bool)
}

// WorkloadTokenExchangeInput carries the parameters for a workload identity
// federation token exchange, parsed from the /oauth/token form body.
type WorkloadTokenExchangeInput struct {
	ClientID     string
	SubjectToken string
	Scope        string
	Audience     string
	Resource     string
	IPAddress    string
}

// WorkloadTokenExchangeResult is the issued token for a successful workload
// identity federation exchange.
type WorkloadTokenExchangeResult struct {
	AccessToken     string
	IssuedTokenType string
	TokenType       string
	ExpiresIn       int
	Scope           string
}

// WorkloadIdentityExchanger exchanges an external OIDC/JWT subject token for a
// platform access token via a configured workload identity federation (section
// 3.21). It is satisfied by a federation-package adapter wired at startup, so
// the oauth package never imports the federation domain.
//
// ExchangeWorkloadToken returns (nil, nil) when no federation trusts the
// token's issuer, signalling the token endpoint to fall back to the standard
// RFC 8693 token-exchange path.
type WorkloadIdentityExchanger interface {
	ExchangeWorkloadToken(ctx context.Context, in WorkloadTokenExchangeInput) (*WorkloadTokenExchangeResult, *apperror.OAuthError)
}

// UpstreamTokenExchangeInput is an RFC 8693 exchange of a token issued by a
// configured identity provider (`subject_issuer` = its identifier), for a
// client the token endpoint has authenticated (IDP-029).
type UpstreamTokenExchangeInput struct {
	ProviderIdentifier string
	SubjectToken       string
	SubjectTokenType   string
	ClientID           string
	Audience           string
	Resource           string
}

// UpstreamTokenExchangeResult is the access token issued for the upstream
// token's user.
type UpstreamTokenExchangeResult struct {
	AccessToken string
	ExpiresIn   int64
}

// UpstreamTokenExchanger validates the upstream token against the provider's
// configuration and its token-exchange gates, and issues our access token.
// Satisfied by an adapter over idp.FederationService.ExchangeUpstreamToken. It
// returns the idp domain's apperror types.
type UpstreamTokenExchanger interface {
	ExchangeUpstreamToken(ctx context.Context, in UpstreamTokenExchangeInput) (*UpstreamTokenExchangeResult, error)
}

// GORM writes a zero UUID literally, and these uuid columns are NOT NULL
// UNIQUE, so a second insert collides; assign one when the caller didn't.
func (c *Client) BeforeCreate(_ *gorm.DB) error {
	if c.ClientUUID == uuid.Nil {
		c.ClientUUID = uuid.New()
	}
	return nil
}

func (c *ClientURI) BeforeCreate(_ *gorm.DB) error {
	if c.ClientURIUUID == uuid.Nil {
		c.ClientURIUUID = uuid.New()
	}
	return nil
}

func (c *ClientIdentityProvider) BeforeCreate(_ *gorm.DB) error {
	if c.ClientIdentityProviderUUID == uuid.Nil {
		c.ClientIdentityProviderUUID = uuid.New()
	}
	return nil
}
