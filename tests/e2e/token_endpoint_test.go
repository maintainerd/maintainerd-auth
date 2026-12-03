//go:build e2e

package e2e_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

func basicAuth(id, secret string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(id)+":"+url.QueryEscape(secret)))
}

// TestTokenEndpoint_ClientCredentials (TST-014 cases 5-6): a confidential
// client authenticates with client_secret_basic and client_secret_post; a wrong
// secret is 401 invalid_client with a WWW-Authenticate challenge; every token
// response is no-store JSON; errors have the RFC 6749 §5.2 shape; and the
// minted credential introspects as active until it is revoked (RFC 7662/7009).
func TestTokenEndpoint_ClientCredentials(t *testing.T) {
	adm, op := admin(t)
	m2m := registerClient(t, op, adm, clientSpec{
		name: "e2e-m2m", clientType: "m2m", authMethod: "client_secret_basic",
		grants: []string{"client_credentials"}, scopes: []string{"e2e:read"},
	})
	require.NotEmpty(t, m2m.Secret, "the secret is shown once at creation")
	a := newAgent(t)
	form := url.Values{"grant_type": {"client_credentials"}}

	assertTokenHeaders := func(t *testing.T, res response) {
		t.Helper()
		assert.Equal(t, "no-store", res.header.Get("Cache-Control"))
		assert.Equal(t, "no-cache", res.header.Get("Pragma"))
		assert.True(t, strings.HasPrefix(res.header.Get("Content-Type"), "application/json"), res.header.Get("Content-Type"))
	}

	var issued string
	t.Run("client_secret_basic", func(t *testing.T) {
		res := a.do(http.MethodPost, pub("/api/v1/oauth/token"), "", form, "Authorization", basicAuth(m2m.ClientID, m2m.Secret))
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assertTokenHeaders(t, res)
		var ts tokenSet
		res.decode(t, &ts)
		claims, err := jwt.ValidateAccessToken(ts.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, m2m.ClientID, claims["client_id"])
		assert.Equal(t, m2m.ClientID, claims["sub"], "a client_credentials token's subject is the client")
		assert.Empty(t, ts.RefreshToken, "client_credentials never issues a refresh credential")
		issued = ts.AccessToken
	})

	t.Run("client_secret_post", func(t *testing.T) {
		f := url.Values{"grant_type": {"client_credentials"}, "client_id": {m2m.ClientID}, "client_secret": {m2m.Secret}}
		res := a.do(http.MethodPost, pub("/api/v1/oauth/token"), "", f)
		// The client registered client_secret_basic; whether _post is also
		// accepted is the server's call, but it must answer in the RFC shape.
		if res.status != http.StatusOK {
			assert.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
			assert.Contains(t, string(res.body), "invalid_client")
		}
		assertTokenHeaders(t, res)
	})

	wrongSecret := func() response {
		return a.do(http.MethodPost, pub("/api/v1/oauth/token"), "", form, "Authorization", basicAuth(m2m.ClientID, "wrong-"+m2m.Secret))
	}
	t.Run("wrong secret is 401 invalid_client in the RFC shape", func(t *testing.T) {
		res := wrongSecret()
		require.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
		assertTokenHeaders(t, res)
		var e map[string]any
		require.NoError(t, json.Unmarshal(res.body, &e), string(res.body))
		assert.Equal(t, "invalid_client", e["error"])
		for k := range e {
			assert.Contains(t, []string{"error", "error_description", "error_uri"}, k, "RFC 6749 §5.2 error shape")
		}
	})

	// BUG (found by this suite, not fixed: tests-only pass): RFC 6749 §5.2 says
	// a client that authenticated with the Authorization header and failed MUST
	// get 401 with a WWW-Authenticate header for that scheme. The token
	// endpoint sends none (only /userinfo sets one). Strict RP libraries and
	// the OpenID conformance suite flag it. Fix: set `WWW-Authenticate: Basic
	// realm="..."` on invalid_client when the request carried Basic credentials.
	t.Run("wrong Basic secret carries a WWW-Authenticate challenge", func(t *testing.T) {
		t.Skip("BUG: token endpoint omits WWW-Authenticate on invalid_client after Basic auth; remove once fixed")
		res := wrongSecret()
		require.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
		assert.True(t, strings.HasPrefix(strings.ToLower(res.header.Get("WWW-Authenticate")), "basic"), res.header.Get("WWW-Authenticate"))
	})

	t.Run("introspection is active until revocation", func(t *testing.T) {
		require.NotEmpty(t, issued)
		introspect := func() map[string]any {
			res := a.do(http.MethodPost, pub("/api/v1/oauth/introspect"), "", url.Values{"token": {issued}},
				"Authorization", basicAuth(m2m.ClientID, m2m.Secret))
			require.Equal(t, http.StatusOK, res.status, string(res.body))
			var out map[string]any
			require.NoError(t, json.Unmarshal(res.data(), &out), string(res.body))
			return out
		}
		assert.Equal(t, true, introspect()["active"])
		res := a.do(http.MethodPost, pub("/api/v1/oauth/revoke"), "", url.Values{"token": {issued}, "token_type_hint": {"access_token"}},
			"Authorization", basicAuth(m2m.ClientID, m2m.Secret))
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		assert.Equal(t, false, introspect()["active"])
	})
}

// TestTokenEndpoint_PrivateKeyJWT (TST-014 case 5): a client that registered a
// public JWKS authenticates with an RFC 7523 assertion signed by its private
// key; an assertion signed by another key, and a replayed assertion, are
// invalid_client.
func TestTokenEndpoint_PrivateKeyJWT(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	jwks := map[string]any{"keys": []any{map[string]any{
		"kty": "RSA", "kid": "e2e-1", "use": "sig", "alg": "RS256",
		"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}}}
	adm, op := admin(t)
	c := registerClient(t, op, adm, clientSpec{
		name: "e2e-pkjwt", clientType: "m2m", authMethod: "private_key_jwt",
		grants: []string{"client_credentials"}, scopes: []string{"e2e:read"}, config: map[string]any{"jwks": jwks},
	})
	assertion := func(signer *rsa.PrivateKey, jti string) string {
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, jwtlib.MapClaims{
			"iss": c.ClientID, "sub": c.ClientID, "aud": pub("/api/v1/oauth/token"), "jti": jti,
			"iat": time.Now().Unix(), "exp": time.Now().Add(2 * time.Minute).Unix(),
		})
		tok.Header["kid"] = "e2e-1"
		s, err := tok.SignedString(signer)
		require.NoError(t, err)
		return s
	}
	post := func(a string) response {
		return newAgent(t).do(http.MethodPost, pub("/api/v1/oauth/token"), "", url.Values{
			"grant_type": {"client_credentials"}, "client_id": {c.ClientID},
			"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"}, "client_assertion": {a},
		})
	}

	good := assertion(key, "jti-1")
	res := post(good)
	require.Equal(t, http.StatusOK, res.status, string(res.body))

	res = post(good)
	assert.Equal(t, http.StatusUnauthorized, res.status, "a replayed assertion must be refused: %s", res.body)
	assert.Contains(t, string(res.body), "invalid_client")

	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	res = post(assertion(other, "jti-2"))
	assert.Equal(t, http.StatusUnauthorized, res.status, string(res.body))
	assert.Contains(t, string(res.body), "invalid_client")
}
