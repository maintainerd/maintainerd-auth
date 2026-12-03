package oauth

import (
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"sort"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// OAuthDiscoveryHandler serves the OpenID Connect discovery document and
// the JSON Web Key Set (JWKS).
type OAuthDiscoveryHandler struct {
	keySvc KeyRotationService
}

// NewOAuthDiscoveryHandler creates a new OAuthDiscoveryHandler.
// keySvc is used to serve JWKS from the DB-backed key rotation service;
// when no DB keys exist it falls back to the in-memory JWT key store.
func NewOAuthDiscoveryHandler(keySvc KeyRotationService) *OAuthDiscoveryHandler {
	return &OAuthDiscoveryHandler{keySvc: keySvc}
}

// introspectionAuthMethods are the client authentications introspection
// accepts: the token endpoint's, minus "none" (TOK-007).
var introspectionAuthMethods = []string{"client_secret_basic", "client_secret_post", "private_key_jwt", "client_secret_jwt"}

// hostedLoginURL is where a browser is sent for the front-channel endpoints
// (authorization, end-session). The /api/v1/oauth routes behind them are the
// hosted login SPA's XHR API: authorize answers with JSON and end_session needs
// the session cookie, which lives on the identity host. Standard RPs navigate the
// browser to the advertised URL, so it must be the SPA page, which then calls the
// API itself (OAU-002).
//
// It is the system-tenant identity host for every tenant: the authorize API
// sends a client of another tenant on to its own {tenant}.identity host
// (writeAuthorizeError), so one issuer and one discovery document suffice (ECO-002).
func hostedLoginURL(path string) string {
	return shared.FrontendURL(shared.FrontendSurfaceIdentity, "", true, path)
}

// supportedScopes is the baseline every client gets without an allow-list,
// so discovery lists exactly what the server grants by default (OAU-030).
func supportedScopes() []string {
	scopes := make([]string, 0, len(baselineScopes))
	for s := range baselineScopes {
		scopes = append(scopes, s)
	}
	sort.Strings(scopes)
	return scopes
}

// Discovery handles GET /.well-known/openid-configuration (OIDC Discovery 1.0).
func (h *OAuthDiscoveryHandler) Discovery(w http.ResponseWriter, r *http.Request) {
	issuer := jwt.TokenIssuer("")

	doc := OAuthDiscoveryResponseDTO{
		Issuer:                           issuer,
		AuthorizationEndpoint:            hostedLoginURL("/oauth/authorize"),
		TokenEndpoint:                    issuer + "/api/v1/oauth/token",
		UserinfoEndpoint:                 issuer + "/api/v1/oauth/userinfo",
		JwksURI:                          issuer + "/.well-known/jwks.json",
		RevocationEndpoint:               issuer + "/api/v1/oauth/revoke",
		IntrospectionEndpoint:            issuer + "/api/v1/oauth/introspect",
		IntrospectionEndpointAuthMethods: introspectionAuthMethods,
		EndSessionEndpoint:               hostedLoginURL("/oauth/end_session"),
		PAREndpoint:                      issuer + "/api/v1/oauth/par",
		DeviceAuthorizationEndpoint:      issuer + "/api/v1/oauth/device_authorization",
		BCAuthorizeEndpoint:              issuer + "/api/v1/oauth/ciba",
		ScopesSupported:                  supportedScopes(),
		ResponseTypesSupp:                []string{"code"},
		ResponseModesSupported:           []string{"query"},
		GrantTypesSupported: []string{
			"authorization_code", "refresh_token", "client_credentials",
			"urn:ietf:params:oauth:grant-type:device_code",
			"urn:ietf:params:oauth:grant-type:token-exchange",
			"urn:openid:params:grant-type:ciba",
		},
		SubjectTypesSupported:             []string{"public"},
		IDTokenSignAlgValues:              []string{"RS256", "PS256"}, // per-tenant token policy
		TokenEndpointAuth:                 []string{"client_secret_basic", "client_secret_post", "none", "private_key_jwt", "client_secret_jwt"},
		TokenEndpointAuthSigningAlgValues: assertionSigningAlgValues,
		// acr_values_supported is what tells an RP it may ask for step-up at the
		// protocol level. Without it there is no discoverable way to request MFA.
		ACRValuesSupported:    []string{jwt.ACRLevel1, jwt.ACRLevel2},
		PromptValuesSupported: []string{"none", "login", "consent", "select_account"},
		ClaimsSupported: []string{
			"sub", "iss", "aud", "exp", "iat", "nbf", "jti", "auth_time",
			"nonce", "acr", "amr", "sid", "scope", "client_id",
			"email", "email_verified", "phone_number", "phone_number_verified",
			"name", "given_name", "family_name", "middle_name", "picture", "updated_at",
			"gender", "birthdate", "zoneinfo", "locale", "address",
		},
		CodeChallengeMethods: []string{"S256"},
		// Request objects are not implemented, by value (`request`) or by an
		// RP-hosted reference (`request_uri`, which is what this OIDC member
		// means); only PAR's urn request_uri works, advertised by the PAR
		// endpoint (OAU-030).
		RequestParameterSupported:    false,
		RequestURIParameterSupported: false,
		DPoPSigningAlgValues:         []string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512"},
		// REQUIRED with backchannel_authentication_endpoint (CIBA Core §4).
		BackchannelTokenDeliveryModes: []string{"poll"},
		// Logout tokens go to the RPs of an ended session, always with its sid
		// (OAU-021).
		BackchannelLogoutSupported:        true,
		BackchannelLogoutSessionSupported: true,
		// end_session frames each RP's frontchannel_logout_uri with iss and sid.
		FrontchannelLogoutSupported:        true,
		FrontchannelLogoutSessionSupported: true,
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", shared.DefaultDiscoveryCacheMaxAge)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}

// AuthorizationServerMetadata handles GET /.well-known/oauth-authorization-server (RFC 8414).
func (h *OAuthDiscoveryHandler) AuthorizationServerMetadata(w http.ResponseWriter, r *http.Request) {
	issuer := jwt.TokenIssuer("")

	doc := OAuthAuthorizationServerMetadataDTO{
		Issuer:                           issuer,
		AuthorizationEndpoint:            hostedLoginURL("/oauth/authorize"),
		TokenEndpoint:                    issuer + "/api/v1/oauth/token",
		JwksURI:                          issuer + "/.well-known/jwks.json",
		RevocationEndpoint:               issuer + "/api/v1/oauth/revoke",
		IntrospectionEndpoint:            issuer + "/api/v1/oauth/introspect",
		IntrospectionEndpointAuthMethods: introspectionAuthMethods,
		PAREndpoint:                      issuer + "/api/v1/oauth/par",
		DeviceAuthorizationEndpoint:      issuer + "/api/v1/oauth/device_authorization",
		// registration_endpoint is deliberately omitted: Dynamic Client
		// Registration is mounted on the CONTROL plane only (see
		// OAuthInternalRouteWithRegistration), so the URL this document would
		// advertise on the public host 404s. Advertising an endpoint that is not
		// reachable here makes conformant clients attempt it and fail — and
		// advertising it at all invites callers to treat client creation as a
		// public, token-gated operation, which is exactly what keeping it on the
		// control plane refuses. Restore this line only if the route is ever
		// mounted on the public plane.
		EndSessionEndpoint:     hostedLoginURL("/oauth/end_session"),
		BCAuthorizeEndpoint:    issuer + "/api/v1/oauth/ciba",
		ScopesSupported:        supportedScopes(),
		ResponseTypesSupported: []string{"code"},
		GrantTypesSupported: []string{
			"authorization_code", "refresh_token", "client_credentials",
			"urn:ietf:params:oauth:grant-type:device_code",
			"urn:ietf:params:oauth:grant-type:token-exchange",
			"urn:openid:params:grant-type:ciba",
		},
		TokenEndpointAuthMethods:          []string{"client_secret_basic", "client_secret_post", "none", "private_key_jwt", "client_secret_jwt"},
		TokenEndpointAuthSigningAlgValues: assertionSigningAlgValues,
		CodeChallengeMethods:              []string{"S256"},
		BackchannelTokenDeliveryModes:     []string{"poll"},
		DPoPSigningAlgValues:              []string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512"},
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", shared.DefaultDiscoveryCacheMaxAge)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}

// JWKS handles GET /.well-known/jwks.json (RFC 7517).
//
// It publishes the active global rows of signing_keys, the one key set every
// replica shares (see startup_signing_key.go). Only keys whose row is active
// are published, so a retired or compromised key leaves every replica's JWKS at
// once, even before the replicas reload their in-memory copies. The in-memory
// set is served only when the table cannot be read.
//
// No `alg` member: the same RSA key signs RS256 or PS256 depending on the
// tenant's token policy, and RFC 7517 §4.4 makes `alg` optional. Labelling it
// RS256 made verifiers that honour the label reject a PS256 tenant's tokens.
func (h *OAuthDiscoveryHandler) JWKS(w http.ResponseWriter, r *http.Request) {
	var keys []JWKKeyDTO
	var err error
	if h.keySvc != nil {
		keys, err = h.keySvc.ListJWKS(r.Context(), 0)
	}
	if h.keySvc == nil || err != nil {
		keys = keys[:0]
		for _, e := range jwt.GetAllPublicKeys() {
			keys = append(keys, JWKKeyDTO{
				Kty: "RSA",
				Use: "sig",
				Kid: e.KID,
				N:   base64URLEncodeUint(e.PubKey.N),
				E:   base64URLEncodeUint(big.NewInt(int64(e.PubKey.E))),
			})
		}
	}

	if len(keys) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "keys not initialised"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", shared.DefaultDiscoveryCacheMaxAge)
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(JWKSResponseDTO{Keys: keys})
}

// base64URLEncodeUint encodes a big.Int as a base64url string without padding
// per JWK RFC 7517 §4.
func base64URLEncodeUint(v *big.Int) string {
	return base64.RawURLEncoding.EncodeToString(v.Bytes())
}
