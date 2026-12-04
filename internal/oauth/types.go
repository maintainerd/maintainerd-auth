package oauth

import (
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/branding"
)

// Authorization Endpoint

// OAuthAuthorizeRequestDTO captures the query parameters for the
// GET /oauth/authorize endpoint (RFC 6749 §4.1.1).
type OAuthAuthorizeRequestDTO struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	IdpHint             string `json:"idp_hint"`
	ScreenHint          string `json:"screen_hint"`
	RegistrationFlow    string `json:"registration_flow"`
	RegistrationFlowID  int64  `json:"-"`
	Prompt              string `json:"prompt"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	// Audience / Resource name the resource server the eventual access token is
	// for (RFC 8707), the way Auth0-style SPAs send it: on the AUTHORIZE request,
	// not the token request. It is validated against client_apis here and bound
	// to the issued code, so the exchange mints `aud` for the requested API even
	// though the token request itself carries no audience. Dropping it here is
	// what handed the consoles tokens with aud = their own client_id, which every
	// api_permissions-gated resource server then rejected with 401.
	Audience string `json:"audience"`
	Resource string `json:"resource"`

	// RequestURI is the RFC 9126 PAR handle. When present every other
	// authorization parameter is taken from the pushed request instead of the
	// query string.
	RequestURI string `json:"request_uri"`
	// Request is the OIDC JAR request object. It is parsed only so the endpoint
	// can refuse it explicitly (request_not_supported) — silently ignoring a
	// signed request object means honouring the unsigned query parameters the
	// RP intended to override.
	Request string `json:"request"`

	// ACRValues is the space-separated list of acceptable authentication context
	// classes (OIDC Core §3.1.2.1). This is how an RP asks for step-up MFA.
	ACRValues string `json:"acr_values"`
	// MaxAge is the maximum elapsed time in seconds since the user last actively
	// authenticated. "" means the RP set no limit; "0" means re-authenticate now.
	MaxAge string `json:"max_age"`
	// MaxAgeSeconds is MaxAge parsed, and MaxAgeSet says whether it was present —
	// max_age=0 is meaningful and cannot be distinguished from "absent" by value.
	MaxAgeSeconds int64 `json:"-"`
	MaxAgeSet     bool  `json:"-"`
	// LoginHint pre-fills the identifier on the hosted login page.
	LoginHint string `json:"login_hint"`
	// ResponseMode selects how the response is returned; only "query" is
	// implemented, and anything else is rejected rather than silently downgraded.
	ResponseMode string `json:"response_mode"`
	// UILocales is the RP's preferred rendering locale list, passed through to the
	// hosted identity app.
	UILocales string `json:"ui_locales"`
}

// OAuthAuthorizeResponseDTO is returned on a successful authorization request
// when the caller is already authenticated and has consented.
type OAuthAuthorizeResponseDTO struct {
	RedirectURI string `json:"redirect_uri"`
}

// OAuthConnectionsResponseDTO lists the login options a client offers so the
// hosted identity app can render its login page: whether username/password is
// available and which OAuth2 providers are connected. It never exposes provider
// config or secrets.
type OAuthConnectionsResponseDTO struct {
	PasswordEnabled     bool                             `json:"password_enabled"`
	RegistrationEnabled bool                             `json:"registration_enabled"`
	MagicLinkEnabled    bool                             `json:"magic_link_enabled"`
	Branding            *branding.ClientBrandingResponse `json:"branding,omitempty"`
	Connections         []OAuthConnectionDTO             `json:"connections"`
}

// OAuthConnectionDTO is one connected identity provider (an OAuth2 login button).
// Identifier is what the identity app passes back as idp_hint on /oauth/authorize.
type OAuthConnectionDTO struct {
	Identifier   string `json:"identifier"`
	DisplayName  string `json:"display_name"`
	Provider     string `json:"provider"`
	ProviderType string `json:"provider_type"`
	IsDefault    bool   `json:"is_default"`
	DisplayOrder int    `json:"display_order"`
}

// OAuthConsentRequiredResponseDTO is returned when the user must approve scopes
// before the authorization code can be issued.
type OAuthConsentRequiredResponseDTO struct {
	ConsentChallenge string `json:"consent_challenge"`
	RedirectURI      string `json:"redirect_uri"`
}

// Consent Endpoint

// OAuthConsentChallengeResponseDTO describes a pending consent challenge for
// the frontend to display.
type OAuthConsentChallengeResponseDTO struct {
	ChallengeID string   `json:"challenge_id"`
	ClientName  string   `json:"client_name"`
	ClientUUID  string   `json:"client_id"`
	Scopes      []string `json:"scopes"`
	RedirectURI string   `json:"redirect_uri"`
	ExpiresAt   int64    `json:"expires_at"`
	// The client's identity (RFC 7591 §2 names): its own branding's logo,
	// privacy and terms links, and its domain as the website. Empty when the
	// client has none; never the tenant's fallback branding (UIX-109).
	ClientLogoURL string `json:"client_logo_url,omitempty"`
	ClientURI     string `json:"client_uri,omitempty"`
	PolicyURI     string `json:"policy_uri,omitempty"`
	TOSURI        string `json:"tos_uri,omitempty"`
	// The API (RFC 8707 resource) the grant is for: its identifier and the
	// display name a person is shown. Empty when the request named none.
	Audience     string `json:"audience,omitempty"`
	AudienceName string `json:"audience_name,omitempty"`
}

// OAuthPendingRequestDTO describes a pending device or CIBA request to the
// signed-in user BEFORE they approve it: which application, which permissions,
// and (CIBA) the binding message from the server's own record. RFC 8628 §5.4
// and CIBA §7.1 (UIX-108).
type OAuthPendingRequestDTO struct {
	ClientName     string   `json:"client_name"`
	ClientID       string   `json:"client_id"`
	Scopes         []string `json:"scopes"`
	BindingMessage string   `json:"binding_message,omitempty"`
	ExpiresAt      int64    `json:"expires_at"`
}

func pendingRequestDTO(client *Client, scopes []string, bindingMessage *string, expiresAt time.Time) *OAuthPendingRequestDTO {
	dto := &OAuthPendingRequestDTO{Scopes: scopes, ExpiresAt: expiresAt.Unix()}
	if dto.Scopes == nil {
		dto.Scopes = []string{}
	}
	if client != nil {
		dto.ClientName = client.DisplayName
		dto.ClientID = ptrOrEmpty(client.Identifier)
	}
	if bindingMessage != nil {
		dto.BindingMessage = *bindingMessage
	}
	return dto
}

// OAuthConsentDecisionDTO captures the user's decision (approve or deny).
type OAuthConsentDecisionDTO struct {
	ChallengeID string `json:"challenge_id"`
	Approved    bool   `json:"approved"`
}

// OAuthConsentDecisionResponseDTO is the redirect returned after the user
// approves or denies consent.
type OAuthConsentDecisionResponseDTO struct {
	RedirectURI string `json:"redirect_uri"`
}

// Token Endpoint

// OAuthTokenRequestDTO captures the form-encoded body of the
// POST /oauth/token endpoint (RFC 6749 §4.1.3, §6).
type OAuthTokenRequestDTO struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	// Audience / Resource name the registered API this token is for (RFC 8707).
	// Without them every access token was stamped aud = the client's own
	// identifier, so a resource server doing the `aud` check RFC 9068 §4 requires
	// could never be handed a token addressed to it and the apis / client_apis /
	// api_permissions model was unreachable from a real token.
	Audience string `json:"audience"`
	Resource string `json:"resource"`
	// Client credentials (from body when token_endpoint_auth_method=client_secret_post)
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	// JWT assertion for private_key_jwt / client_secret_jwt (RFC 7523)
	ClientAssertionType string `json:"client_assertion_type"`
	ClientAssertion     string `json:"client_assertion"`
	// DPoP proof JWK thumbprint (RFC 9449) — set by the handler after proof validation.
	DPoPThumbprint string `json:"-"`
}

// OAuthTokenResponseDTO is the JSON body returned by the token endpoint on
// success (RFC 6749 §5.1).
type OAuthTokenResponseDTO struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

// Revocation Endpoint (RFC 7009)

// OAuthRevokeRequestDTO captures the form-encoded body of the
// POST /oauth/revoke endpoint.
type OAuthRevokeRequestDTO struct {
	Token         string `json:"token"`
	TokenTypeHint string `json:"token_type_hint"`
	// Client credentials (from body when token_endpoint_auth_method=client_secret_post)
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// Introspection Endpoint (RFC 7662)

// OAuthIntrospectRequestDTO captures the form-encoded body of the
// POST /oauth/introspect endpoint.
type OAuthIntrospectRequestDTO struct {
	Token         string `json:"token"`
	TokenTypeHint string `json:"token_type_hint"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
}

// OAuthIntrospectResponseDTO is the JSON body returned by the introspection
// endpoint (RFC 7662 §2.2).
type OAuthIntrospectResponseDTO struct {
	Active    bool   `json:"active"`
	Scope     string `json:"scope,omitempty"`
	ClientID  string `json:"client_id,omitempty"`
	Username  string `json:"username,omitempty"`
	TokenType string `json:"token_type,omitempty"`
	Exp       int64  `json:"exp,omitempty"`
	Iat       int64  `json:"iat,omitempty"`
	Nbf       int64  `json:"nbf,omitempty"`
	Sub       string `json:"sub,omitempty"`
	Aud       string `json:"aud,omitempty"`
	Iss       string `json:"iss,omitempty"`
	Jti       string `json:"jti,omitempty"`
	// TOK-007: what a resource server needs to authorize the call — the DPoP
	// binding (RFC 9449 §6.2), the tenant and the API permissions.
	Cnf         map[string]any `json:"cnf,omitempty"`
	TenantID    string         `json:"tenant_id,omitempty"`
	Permissions []string       `json:"permissions,omitempty"`
}

// Discovery / Well-Known (RFC 8414)

// OAuthDiscoveryResponseDTO is the JSON body for the
// GET /.well-known/openid-configuration endpoint.
type OAuthDiscoveryResponseDTO struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	JwksURI               string `json:"jwks_uri"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
	IntrospectionEndpoint string `json:"introspection_endpoint,omitempty"`
	// A public client cannot introspect (TOK-007), so "none" is not listed.
	IntrospectionEndpointAuthMethods []string `json:"introspection_endpoint_auth_methods_supported,omitempty"`
	// The endpoints below are all reachable on the public host and were simply
	// missing from the OIDC document even though the RFC 8414 document listed
	// them. An RP doing conformant OIDC discovery could not find RP-initiated
	// logout at all.
	EndSessionEndpoint          string   `json:"end_session_endpoint,omitempty"`
	PAREndpoint                 string   `json:"pushed_authorization_request_endpoint,omitempty"`
	DeviceAuthorizationEndpoint string   `json:"device_authorization_endpoint,omitempty"`
	BCAuthorizeEndpoint         string   `json:"backchannel_authentication_endpoint,omitempty"`
	ScopesSupported             []string `json:"scopes_supported"`
	ResponseTypesSupp           []string `json:"response_types_supported"`
	ResponseModesSupported      []string `json:"response_modes_supported,omitempty"`
	GrantTypesSupported         []string `json:"grant_types_supported"`
	SubjectTypesSupported       []string `json:"subject_types_supported"`
	IDTokenSignAlgValues        []string `json:"id_token_signing_alg_values_supported"`
	TokenEndpointAuth           []string `json:"token_endpoint_auth_methods_supported"`
	// REQUIRED by OIDC Discovery 1.0 §3 whenever private_key_jwt or
	// client_secret_jwt is advertised, which it is.
	TokenEndpointAuthSigningAlgValues []string `json:"token_endpoint_auth_signing_alg_values_supported,omitempty"`
	ACRValuesSupported                []string `json:"acr_values_supported,omitempty"`
	PromptValuesSupported             []string `json:"prompt_values_supported,omitempty"`
	ClaimsSupported                   []string `json:"claims_supported,omitempty"`
	CodeChallengeMethods              []string `json:"code_challenge_methods_supported"`
	RequestParameterSupported         bool     `json:"request_parameter_supported"`
	RequestURIParameterSupported      bool     `json:"request_uri_parameter_supported"`
	DPoPSigningAlgValues              []string `json:"dpop_signing_alg_values_supported,omitempty"`
	BackchannelTokenDeliveryModes     []string `json:"backchannel_token_delivery_modes_supported,omitempty"`
	BackchannelLogoutSupported        bool     `json:"backchannel_logout_supported"`
	BackchannelLogoutSessionSupported bool     `json:"backchannel_logout_session_supported"`
	// OIDC Front-Channel Logout 1.0 §3.
	FrontchannelLogoutSupported        bool `json:"frontchannel_logout_supported"`
	FrontchannelLogoutSessionSupported bool `json:"frontchannel_logout_session_supported"`
}

// JWKS (RFC 7517)

// JWKSResponseDTO is the JSON Web Key Set.
type JWKSResponseDTO struct {
	Keys []JWKKeyDTO `json:"keys"`
}

// JWKKeyDTO is a single JSON Web Key (RSA public key).
type JWKKeyDTO struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	Alg string `json:"alg,omitempty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// UserInfo (OpenID Connect Core §5.3)

// OAuthUserInfoResponseDTO is the JSON body for GET /oauth/userinfo.
type OAuthUserInfoResponseDTO struct {
	Sub           string `json:"sub"`
	Email         string `json:"email,omitempty"`
	EmailVerified bool   `json:"email_verified,omitempty"`
	Phone         string `json:"phone_number,omitempty"`
	PhoneVerified bool   `json:"phone_number_verified,omitempty"`
	Name          string `json:"name,omitempty"`
	GivenName     string `json:"given_name,omitempty"`
	FamilyName    string `json:"family_name,omitempty"`
	MiddleName    string `json:"middle_name,omitempty"`
	Picture       string `json:"picture,omitempty"`
	Gender        string `json:"gender,omitempty"`
	Birthdate     string `json:"birthdate,omitempty"`
	Zoneinfo      string `json:"zoneinfo,omitempty"`
	Locale        string `json:"locale,omitempty"`
	UpdatedAt     int64  `json:"updated_at,omitempty"`
	// Address is the OIDC structured address claim (Core §5.1.1).
	Address map[string]any `json:"address,omitempty"`
}

// Consent Grant Management (admin)

// OAuthConsentGrantResponseDTO represents a persisted consent grant.
type OAuthConsentGrantResponseDTO struct {
	ConsentGrantUUID string   `json:"consent_grant_id"`
	ClientName       string   `json:"client_name"`
	ClientUUID       string   `json:"client_id"`
	Scopes           []string `json:"scopes"`
	GrantedAt        string   `json:"granted_at"`
	UpdatedAt        string   `json:"updated_at"`
}

// OAuth Authorization Server Metadata (RFC 8414)

// OAuthAuthorizationServerMetadataDTO is the JSON body for
// GET /.well-known/oauth-authorization-server (RFC 8414). Unlike the OIDC
// discovery document it omits OIDC-specific fields (userinfo, id_token_alg).
type OAuthAuthorizationServerMetadataDTO struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JwksURI               string `json:"jwks_uri"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
	// omitempty for the same reason as on the OIDC document: introspection is
	// control-plane only and is not reachable on the public host.
	IntrospectionEndpoint             string   `json:"introspection_endpoint,omitempty"`
	IntrospectionEndpointAuthMethods  []string `json:"introspection_endpoint_auth_methods_supported,omitempty"`
	PAREndpoint                       string   `json:"pushed_authorization_request_endpoint,omitempty"`
	DeviceAuthorizationEndpoint       string   `json:"device_authorization_endpoint,omitempty"`
	RegistrationEndpoint              string   `json:"registration_endpoint,omitempty"`
	BCAuthorizeEndpoint               string   `json:"backchannel_authentication_endpoint,omitempty"`
	EndSessionEndpoint                string   `json:"end_session_endpoint,omitempty"`
	ScopesSupported                   []string `json:"scopes_supported"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	TokenEndpointAuthMethods          []string `json:"token_endpoint_auth_methods_supported"`
	TokenEndpointAuthSigningAlgValues []string `json:"token_endpoint_auth_signing_alg_values_supported,omitempty"`
	CodeChallengeMethods              []string `json:"code_challenge_methods_supported"`
	BackchannelTokenDeliveryModes     []string `json:"backchannel_token_delivery_modes_supported,omitempty"`
	DPoPSigningAlgValues              []string `json:"dpop_signing_alg_values_supported,omitempty"`
	DPoPBindingRequired               bool     `json:"dpop_bound_access_tokens_required,omitempty"`
}

// Pushed Authorization Requests (RFC 9126)

// OAuthPARRequestDTO is the form-encoded body of POST /oauth/par.
type OAuthPARRequestDTO struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	Nonce               string `json:"nonce"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Audience            string `json:"audience"`
	Resource            string `json:"resource"`
	Prompt              string `json:"prompt"`
	MaxAge              string `json:"max_age"`
	ACRValues           string `json:"acr_values"`
	LoginHint           string `json:"login_hint"`
	UILocales           string `json:"ui_locales"`
	IdpHint             string `json:"idp_hint"`
	ScreenHint          string `json:"screen_hint"`
	// Client credentials (from body when token_endpoint_auth_method=client_secret_post)
	ClientSecret string `json:"client_secret"`
}

// OAuthPARResponseDTO is returned by POST /oauth/par on success (RFC 9126 §2.2).
type OAuthPARResponseDTO struct {
	RequestURI string `json:"request_uri"`
	ExpiresIn  int    `json:"expires_in"`
}

// Device Authorization Grant (RFC 8628)

// OAuthDeviceAuthorizationRequestDTO is the form-encoded body of
// POST /oauth/device_authorization (RFC 8628 §3.1).
type OAuthDeviceAuthorizationRequestDTO struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	Scope        string `json:"scope"`
	// Audience / Resource name the API the token is for (RFC 8707), verified
	// with the same client→API rule as the code grant.
	Audience string `json:"audience"`
	Resource string `json:"resource"`
}

// OAuthDeviceAuthorizationResponseDTO is returned on a successful device
// authorization request (RFC 8628 §3.2).
type OAuthDeviceAuthorizationResponseDTO struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete,omitempty"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// OAuthDeviceVerifyRequestDTO is posted when the user submits the user_code
// at the verification URI.
type OAuthDeviceVerifyRequestDTO struct {
	UserCode string `json:"user_code"`
}

// OAuthDeviceTokenRequestDTO captures the fields for polling POST /oauth/token
// with grant_type=urn:ietf:params:oauth:grant-type:device_code (RFC 8628 §3.4).
type OAuthDeviceTokenRequestDTO struct {
	DeviceCode   string `json:"device_code"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// Token Exchange (RFC 8693)

// OAuthTokenExchangeRequestDTO captures the fields for
// POST /oauth/token with grant_type=urn:ietf:params:oauth:grant-type:token-exchange
// (RFC 8693 §2.1).
type OAuthTokenExchangeRequestDTO struct {
	SubjectToken       string `json:"subject_token"`
	SubjectTokenType   string `json:"subject_token_type"`
	ActorToken         string `json:"actor_token"`
	ActorTokenType     string `json:"actor_token_type"`
	RequestedTokenType string `json:"requested_token_type"`
	Resource           string `json:"resource"`
	Audience           string `json:"audience"`
	Scope              string `json:"scope"`
	ClientID           string `json:"client_id"`
	ClientSecret       string `json:"client_secret"`
	// SubjectIssuer names the identity provider that issued subject_token
	// (Keycloak's `subject_issuer`): an upstream token exchange (IDP-029).
	SubjectIssuer string `json:"subject_issuer"`
	// DPoPThumbprint is the key thumbprint of a validated DPoP proof on the
	// request, set by the handler (OAU-038).
	DPoPThumbprint string `json:"-"`
}

// OAuthTokenExchangeResponseDTO is the response from a successful token exchange
// (RFC 8693 §2.2).
type OAuthTokenExchangeResponseDTO struct {
	AccessToken     string `json:"access_token"`
	IssuedTokenType string `json:"issued_token_type"`
	TokenType       string `json:"token_type"`
	ExpiresIn       int64  `json:"expires_in"`
	Scope           string `json:"scope,omitempty"`
	RefreshToken    string `json:"refresh_token,omitempty"`
}

// Dynamic Client Registration (RFC 7591)

// OAuthClientRegistrationRequestDTO is the JSON body for
// POST /oauth/register (RFC 7591 §2).
type OAuthClientRegistrationRequestDTO struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	// IDTokenSignedResponseAlg is RS256 or PS256; empty = the tenant default.
	IDTokenSignedResponseAlg string   `json:"id_token_signed_response_alg"`
	LogoURI                  string   `json:"logo_uri"`
	PolicyURI                string   `json:"policy_uri"`
	TOSURI                   string   `json:"tos_uri"`
	Contacts                 []string `json:"contacts"`
	// Additional fields used internally to associate the client with a tenant/IDP.
	IdentityProviderID int64 `json:"identity_provider_id"`
}

// OAuthClientRegistrationResponseDTO is the JSON body returned by
// POST /oauth/register on success (RFC 7591 §3.2).
type OAuthClientRegistrationResponseDTO struct {
	ClientID                 string   `json:"client_id"`
	ClientSecret             string   `json:"client_secret,omitempty"`
	ClientIDIssuedAt         int64    `json:"client_id_issued_at"`
	ClientSecretExpiresAt    int64    `json:"client_secret_expires_at"`
	ClientName               string   `json:"client_name"`
	RedirectURIs             []string `json:"redirect_uris"`
	GrantTypes               []string `json:"grant_types"`
	ResponseTypes            []string `json:"response_types"`
	TokenEndpointAuthMethod  string   `json:"token_endpoint_auth_method"`
	Scope                    string   `json:"scope,omitempty"`
	IDTokenSignedResponseAlg string   `json:"id_token_signed_response_alg,omitempty"`
	// RFC 7591 §2 display links, as registered (UIX-109).
	LogoURI   string `json:"logo_uri,omitempty"`
	PolicyURI string `json:"policy_uri,omitempty"`
	TOSURI    string `json:"tos_uri,omitempty"`
}

// Backchannel Logout (OIDC Back-Channel Logout 1.0)

// OAuthBackchannelLogoutRequestDTO is the form-encoded body for
// POST /oauth/logout/backchannel.
type OAuthBackchannelLogoutRequestDTO struct {
	LogoutToken string `json:"logout_token"`
}

// RP-Initiated Logout (OIDC Session Management 1.0)

// OAuthEndSessionRequestDTO captures the query parameters for
// GET /oauth/end_session (OIDC Session Management 1.0).
type OAuthEndSessionRequestDTO struct {
	IDTokenHint           string `json:"id_token_hint"`
	PostLogoutRedirectURI string `json:"post_logout_redirect_uri"`
	State                 string `json:"state"`
	ClientID              string `json:"client_id"`
}

// CIBA — Client-Initiated Backchannel Authentication (RFC 9126)

// OAuthCIBARequestDTO is the form-encoded body for POST /oauth/bc-authorize.
type OAuthCIBARequestDTO struct {
	Scope                   string `json:"scope"`
	ClientNotificationToken string `json:"client_notification_token"`
	ACRValues               string `json:"acr_values"`
	LoginHint               string `json:"login_hint"`
	LoginHintToken          string `json:"login_hint_token"`
	IDTokenHint             string `json:"id_token_hint"`
	BindingMessage          string `json:"binding_message"`
	UserCode                string `json:"user_code"`
	RequestedExpiry         int    `json:"requested_expiry"`
	ClientID                string `json:"client_id"`
	ClientSecret            string `json:"client_secret"`
	// Audience / Resource as on the device grant (RFC 8707).
	Audience string `json:"audience"`
	Resource string `json:"resource"`
}

// OAuthCIBAResponseDTO is returned on a successful bc-authorize request.
type OAuthCIBAResponseDTO struct {
	AuthReqID string `json:"auth_req_id"`
	ExpiresIn int    `json:"expires_in"`
	Interval  int    `json:"interval"`
}

// OAuthCIBATokenRequestDTO captures the polling request at POST /oauth/token
// with grant_type=urn:openid:params:grant-type:ciba.
type OAuthCIBATokenRequestDTO struct {
	AuthReqID    string `json:"auth_req_id"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}
