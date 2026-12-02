package idp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// TST-005 cases 6-9: the id_token's nonce check in exchangeUpstreamCode. The
// upstream IdP is a real discovery + JWKS server; only the code-for-token call
// is stubbed, so validateOIDCToken runs for real before the nonce comparison.
func TestExchangeUpstreamCode_Nonce(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var issuer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_, _ = w.Write([]byte(`{"issuer":"` + issuer + `","jwks_uri":"` + issuer + `/keys"}`))
		case "/keys":
			_, _ = w.Write([]byte(`{"keys":[` + rsaPublicJWK(key, "k1") + `]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	issuer = server.URL
	origClient := idpHTTPClientFactory
	idpHTTPClientFactory = server.Client
	t.Cleanup(func() { idpHTTPClientFactory = origClient })

	idToken := func(nonce string) string {
		claims := jwtlib.MapClaims{
			"iss": issuer, "aud": "upstream-client", "sub": "ext-sub",
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		}
		if nonce != "" {
			claims["nonce"] = nonce
		}
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
		tok.Header["kid"] = "k1"
		raw, err := tok.SignedString(key)
		require.NoError(t, err)
		return raw
	}
	upstreamReturns := func(t *testing.T, rawIDToken string) {
		t.Helper()
		orig := idpOAuth2ExchangeWithPKCE
		t.Cleanup(func() { idpOAuth2ExchangeWithPKCE = orig })
		idpOAuth2ExchangeWithPKCE = func(context.Context, *oauth2.Config, string, string) (*oauth2.Token, error) {
			tok := &oauth2.Token{AccessToken: "upstream-at"}
			if rawIDToken == "" {
				return tok, nil
			}
			return tok.WithExtra(map[string]any{"id_token": rawIDToken}), nil
		}
	}
	idp := &IdentityProvider{Provider: "oidc", Issuer: &issuer, ProviderClientID: ptrTo("upstream-client")}
	cfg := OIDCProviderConfig{TokenEndpoint: issuer + "/token"}
	exchange := func(storedNonce string) (map[string]any, error) {
		_, claims, err := (&federationService{}).exchangeUpstreamCode(context.Background(), idp, cfg,
			"secret", "code", "verifier", storedNonce, "https://auth.example.com/cb")
		return claims, err
	}

	t.Run("matching nonce is accepted", func(t *testing.T) {
		upstreamReturns(t, idToken("n-123"))
		claims, err := exchange("n-123")
		require.NoError(t, err)
		assert.Equal(t, "ext-sub", claims["sub"])
	})
	t.Run("a different nonce is refused", func(t *testing.T) {
		upstreamReturns(t, idToken("attacker-nonce"))
		_, err := exchange("n-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "nonce mismatch")
	})
	t.Run("an absent nonce claim is accepted (LinkedIn)", func(t *testing.T) {
		upstreamReturns(t, idToken(""))
		_, err := exchange("n-123")
		require.NoError(t, err)
	})
	t.Run("an empty stored nonce fails closed", func(t *testing.T) {
		upstreamReturns(t, idToken("n-123"))
		_, err := exchange("")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing nonce")
	})
	t.Run("no id_token from an OIDC provider is refused", func(t *testing.T) {
		upstreamReturns(t, "")
		_, err := exchange("n-123")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "did not return an id_token")
	})
}

func ptrTo(s string) *string { return &s }
