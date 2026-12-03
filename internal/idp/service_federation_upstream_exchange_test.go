package idp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// IDP-029: an upstream ACCESS token is exchanged at /oauth/token (RFC 8693 with
// subject_issuer). It is validated as an access token against the provider's
// accepted audiences (not as an ID token for our upstream client id), and the
// provider's and the connection's allow_token_exchange still gate it.
func TestFederationService_ExchangeUpstreamToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const api = "https://api.example.com"
	var issuer string
	introspection := map[string]any{"active": true, "sub": "ext-sub", "aud": api}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_, _ = w.Write([]byte(`{"issuer":"` + issuer + `","jwks_uri":"` + issuer + `/keys","introspection_endpoint":"` + issuer + `/introspect"}`))
		case "/keys":
			_, _ = w.Write([]byte(`{"keys":[` + rsaPublicJWK(key, "k1") + `]}`))
		case "/introspect":
			if id, secret, ok := r.BasicAuth(); !ok || id != "upstream-client" || secret != "upstream-secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(introspection)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	issuer = server.URL
	origClient := idpHTTPClientFactory
	idpHTTPClientFactory = server.Client
	t.Cleanup(func() { idpHTTPClientFactory = origClient })

	sign := func(typ string, claims jwtlib.MapClaims) string {
		base := jwtlib.MapClaims{"iss": issuer, "sub": "ext-sub", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "jti": time.Now().String()}
		for k, v := range claims {
			base[k] = v
		}
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, base)
		tok.Header["kid"] = "k1"
		if typ != "" {
			tok.Header["typ"] = typ
		}
		raw, err := tok.SignedString(key)
		require.NoError(t, err)
		return raw
	}

	type setup struct {
		providerOff bool
		grant       *TokenExchangeGrant
		config      string
	}
	run := func(t *testing.T, st setup, tokenType, token string) error {
		t.Helper()
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		cfg := st.config
		if cfg == "" {
			cfg = `{"issuer":"` + issuer + `","client_id":"upstream-client","client_secret":"upstream-secret","access_token_audiences":["` + api + `"]}`
		}
		idp := &IdentityProvider{IdentityProviderID: 1, Identifier: "idp-1", Provider: "oidc", Status: "active", TenantID: 1, Config: datatypes.JSON(cfg), AllowTokenExchange: !st.providerOff}
		promoteIDPConfigColumns(idp)
		grant := st.grant
		if grant == nil {
			// Confidential, and no secret is sent: the token endpoint already
			// authenticated the client, so the connection only has to allow it.
			grant = &TokenExchangeGrant{AllowTokenExchange: true, TokenEndpointAuthMethod: "private_key_jwt"}
		}
		svc := &federationService{
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			idpRepo:          &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil }},
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			userRepo:         &mockUserRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) { return federationClient(), nil },
				findTokenExchangeGrantFn:            func(string, string) (*TokenExchangeGrant, error) { return grant, nil },
			},
		}
		_, err := svc.ExchangeUpstreamToken(context.Background(), UpstreamTokenExchangeInput{
			ProviderIdentifier: "idp-1", SubjectToken: token, SubjectTokenType: tokenType, ClientID: "app",
		})
		return err
	}
	// An unknown identity with JIT off: an accepted token stops at the JIT gate.
	accepted := func(t *testing.T, err error) {
		t.Helper()
		assert.ErrorContains(t, err, "JIT provisioning is disabled")
	}
	refused := func(t *testing.T, err error) {
		t.Helper()
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauthorized)
	}

	t.Run("an RFC 9068 access token for an accepted API audience is exchanged", func(t *testing.T) {
		accepted(t, run(t, setup{}, UpstreamTokenTypeAccessToken, sign("at+jwt", jwtlib.MapClaims{"aud": api, "client_id": "spa"})))
	})
	t.Run("provider markers: Cognito token_use, Okta scp", func(t *testing.T) {
		accepted(t, run(t, setup{}, UpstreamTokenTypeJWT, sign("JWT", jwtlib.MapClaims{"aud": api, "token_use": "access"})))
		accepted(t, run(t, setup{}, UpstreamTokenTypeAccessToken, sign("JWT", jwtlib.MapClaims{"aud": []string{"other", api}, "scp": []string{"read"}})))
	})
	t.Run("an ID token presented as an access token is refused", func(t *testing.T) {
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, sign("JWT", jwtlib.MapClaims{"aud": api, "nonce": "n", "scope": "openid"})))
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, sign("JWT", jwtlib.MapClaims{"aud": api, "token_use": "id"})))
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, sign("JWT", jwtlib.MapClaims{"aud": api})))
	})
	t.Run("an audience the provider does not accept is refused", func(t *testing.T) {
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, sign("at+jwt", jwtlib.MapClaims{"aud": "upstream-client"})))
	})
	t.Run("a provider without access_token_audiences refuses access tokens", func(t *testing.T) {
		cfg := `{"issuer":"` + issuer + `","client_id":"upstream-client"}`
		refused(t, run(t, setup{config: cfg}, UpstreamTokenTypeAccessToken, sign("at+jwt", jwtlib.MapClaims{"aud": api})))
	})
	t.Run("a token signed by another key is refused", func(t *testing.T) {
		raw := sign("at+jwt", jwtlib.MapClaims{"aud": api})
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, raw[:len(raw)-4]+"AAAA"))
	})
	t.Run("the provider's and the connection's opt-in gate it", func(t *testing.T) {
		var forbidden *apperror.ForbiddenError
		tok := func() string { return sign("at+jwt", jwtlib.MapClaims{"aud": api}) }
		require.ErrorAs(t, run(t, setup{providerOff: true}, UpstreamTokenTypeAccessToken, tok()), &forbidden)
		require.ErrorAs(t, run(t, setup{grant: &TokenExchangeGrant{TokenEndpointAuthMethod: "none"}}, UpstreamTokenTypeAccessToken, tok()), &forbidden)
	})
	t.Run("an opaque token is introspected at the provider", func(t *testing.T) {
		introspection = map[string]any{"active": true, "sub": "ext-sub", "aud": api, "exp": float64(time.Now().Add(time.Hour).Unix())}
		accepted(t, run(t, setup{}, UpstreamTokenTypeAccessToken, "opaque-token-1"))
		introspection = map[string]any{"active": true, "sub": "ext-sub", "client_id": api}
		accepted(t, run(t, setup{}, UpstreamTokenTypeAccessToken, "opaque-token-2"))
		introspection = map[string]any{"active": false}
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, "opaque-token-3"))
		introspection = map[string]any{"active": true, "sub": "ext-sub", "aud": "someone-else"}
		refused(t, run(t, setup{}, UpstreamTokenTypeAccessToken, "opaque-token-4"))
	})
	t.Run("an unsupported subject_token_type is refused", func(t *testing.T) {
		var validationErr *apperror.ValidationError
		require.ErrorAs(t, run(t, setup{}, "urn:ietf:params:oauth:token-type:refresh_token", "x"), &validationErr)
	})
}
