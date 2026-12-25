//go:build integration

package integration_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// dpopProof signs a fresh RFC 9449 proof (new jti each call) with key; a
// non-empty nonce is carried as the server nonce claim, and accessToken, when
// given, is hashed into ath as a resource request needs.
func dpopProof(t *testing.T, key *ecdsa.PrivateKey, method, htu, nonce string, accessToken ...string) string {
	t.Helper()
	b64 := base64.RawURLEncoding.EncodeToString
	claims := jwtlib.MapClaims{"jti": uuid.NewString(), "htm": method, "htu": htu, "iat": time.Now().Unix()}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	if len(accessToken) > 0 {
		claims["ath"] = dpop.AccessTokenHash(accessToken[0])
	}
	tok := jwtlib.NewWithClaims(jwtlib.SigningMethodES256, claims)
	tok.Header["typ"] = "dpop+jwt"
	tok.Header["jwk"] = map[string]string{"kty": "EC", "crv": "P-256",
		"x": b64(key.X.FillBytes(make([]byte, 32))), "y": b64(key.Y.FillBytes(make([]byte, 32)))}
	s, err := tok.SignedString(key)
	require.NoError(t, err)
	return s
}

type dpopTokenResponse struct {
	status    int
	nonce     string
	errCode   string
	tokenType string
	token     string
}

// TestDPoPNonce_ReplayAtTheTokenEndpoint (TST-012 case 7, HTTP level): a
// dpop_required client must answer the server-nonce challenge. A nonce is
// accepted once: a second request carrying it (with a fresh proof, so the
// proof-jti replay guard is not what refuses it) is answered use_dpop_nonce
// with a new nonce, and of ten concurrent requests carrying one nonce exactly
// one gets a token.
func TestDPoPNonce_ReplayAtTheTokenEndpoint(t *testing.T) {
	admin, op := operator(t)
	status, body, err := harness.Do(http.MethodPost, env.Internal.URL+"/api/v1/clients", op, map[string]any{
		"name": fmt.Sprintf("dpop-nonce-%d", time.Now().UnixNano()%1_000_000_000), "display_name": "DPoP nonce M2M", "client_type": "m2m",
		"domain": "dpop-nonce.external.test", "status": "active", "identity_provider_id": admin.IdentityProvUUID, "dpop_required": true,
		"config": map[string]any{"grant_types": []string{"client_credentials"}, "token_endpoint_auth_method": "client_secret_basic",
			"allowed_scopes": []string{"svc:read"}},
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status, string(body))
	var created struct {
		Client struct {
			Identifier string `json:"identifier"`
		} `json:"client"`
		Credentials struct {
			ClientSecret string `json:"client_secret"`
		} `json:"credentials"`
	}
	require.NoError(t, json.Unmarshal(unwrap(body), &created))
	require.NotEmpty(t, created.Credentials.ClientSecret, string(body))
	basic := base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(created.Client.Identifier) + ":" + url.QueryEscape(created.Credentials.ClientSecret)))

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tokenURL := env.Public.URL + "/api/v1/oauth/token"
	call := func(nonce string) dpopTokenResponse {
		req, err := http.NewRequest(http.MethodPost, tokenURL, strings.NewReader(url.Values{"grant_type": {"client_credentials"}}.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Basic "+basic)
		req.Header.Set("DPoP", dpopProof(t, key, http.MethodPost, tokenURL, nonce))
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var out struct {
			Error       string `json:"error"`
			TokenType   string `json:"token_type"`
			AccessToken string `json:"access_token"`
		}
		_ = json.Unmarshal(raw, &out)
		return dpopTokenResponse{resp.StatusCode, resp.Header.Get("DPoP-Nonce"), out.Error, out.TokenType, out.AccessToken}
	}
	challenge := func(t *testing.T, r dpopTokenResponse) string {
		t.Helper()
		require.Equal(t, http.StatusBadRequest, r.status)
		require.Equal(t, "use_dpop_nonce", r.errCode)
		require.NotEmpty(t, r.nonce, "the challenge carries a fresh DPoP-Nonce")
		assert.Empty(t, r.token)
		return r.nonce
	}

	t.Run("sequential replay", func(t *testing.T) {
		nonce := challenge(t, call(""))

		first := call(nonce)
		require.Equal(t, http.StatusOK, first.status, "the issued nonce is accepted once: %+v", first)
		assert.Equal(t, "DPoP", first.tokenType)
		assert.NotEmpty(t, first.token)

		replay := call(nonce)
		next := challenge(t, replay)
		assert.NotEqual(t, nonce, next, "a replayed nonce is answered with a new one, never accepted again")

		assert.Equal(t, http.StatusOK, call(next).status, "the new nonce works once")
	})

	t.Run("an unknown nonce is challenged", func(t *testing.T) {
		challenge(t, call("not-a-server-nonce"))
	})

	t.Run("concurrent replay", func(t *testing.T) {
		nonce := challenge(t, call(""))
		results := make([]dpopTokenResponse, 10)
		var mu sync.Mutex
		raceN(len(results), func(i int) {
			r := call(nonce)
			mu.Lock()
			results[i] = r
			mu.Unlock()
		})
		var ok, refused int
		for _, r := range results {
			switch {
			case r.status == http.StatusOK:
				ok++
				assert.NotEmpty(t, r.token)
			case r.errCode == "use_dpop_nonce":
				refused++
				assert.NotEqual(t, nonce, r.nonce)
			// A burst from one client may also meet the token endpoint's rate
			// limit first; that is a refusal too, never a redemption.
			case r.status == http.StatusTooManyRequests:
				refused++
			default:
				t.Errorf("unexpected response %+v", r)
			}
		}
		assert.Equal(t, 1, ok, "exactly one request redeems the nonce")
		assert.Equal(t, len(results)-1, refused, "every other request is refused: challenged again or rate limited")
	})
}
