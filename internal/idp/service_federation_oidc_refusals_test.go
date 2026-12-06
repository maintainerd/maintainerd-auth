package idp

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// upstreamOIDC is a real discovery + JWKS server whose published keys can be
// swapped, to play an upstream IdP rotating its signing key.
type upstreamOIDC struct {
	issuer    string
	mu        sync.Mutex
	keys      string // JWKS "keys" members
	jwksFetch atomic.Int32
}

func newUpstreamOIDC(t *testing.T, published string) *upstreamOIDC {
	u := &upstreamOIDC{keys: published}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_, _ = w.Write([]byte(`{"issuer":"` + u.issuer + `","jwks_uri":"` + u.issuer + `/keys"}`))
		case "/keys":
			u.jwksFetch.Add(1)
			u.mu.Lock()
			defer u.mu.Unlock()
			_, _ = w.Write([]byte(`{"keys":[` + u.keys + `]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	u.issuer = srv.URL
	orig := idpHTTPClientFactory
	idpHTTPClientFactory = srv.Client
	t.Cleanup(func() { idpHTTPClientFactory = orig })
	return u
}

func (u *upstreamOIDC) publish(keys string) { u.mu.Lock(); u.keys = keys; u.mu.Unlock() }

func signUpstream(t *testing.T, method jwtlib.SigningMethod, key any, kid string, claims jwtlib.MapClaims) string {
	t.Helper()
	tok := jwtlib.NewWithClaims(method, claims)
	if kid != "" {
		tok.Header["kid"] = kid
	}
	raw, err := tok.SignedString(key)
	require.NoError(t, err)
	return raw
}

// TestValidateOIDCToken_Refusals (TST-005 cases 1-4): every upstream id_token
// below is refused by validateOIDCToken, the gate in front of federated login.
// The baseline proves the fixture would otherwise be accepted.
func TestValidateOIDCToken_Refusals(t *testing.T) {
	k1, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	k2, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	stranger, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	up := newUpstreamOIDC(t, rsaPublicJWK(k1, "k1")+","+rsaPublicJWK(k2, "k2"))
	now := time.Now()
	claims := func(over map[string]any) jwtlib.MapClaims {
		c := jwtlib.MapClaims{"iss": up.issuer, "aud": "client", "sub": "ext-sub",
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}
		for k, v := range over {
			if v == nil {
				delete(c, k)
			} else {
				c[k] = v
			}
		}
		return c
	}
	svc := &federationService{}
	validate := func(raw string) error {
		_, err := svc.validateOIDCToken(context.Background(), up.issuer, "client", raw)
		return err
	}

	require.NoError(t, validate(signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(nil))), "baseline must verify")

	unsigned := func(alg string) string {
		tok := jwtlib.NewWithClaims(jwtlib.SigningMethodNone, claims(nil))
		tok.Header["alg"] = alg
		s, err := tok.SigningString()
		require.NoError(t, err)
		return s + "."
	}
	refused := map[string]string{
		// case 1
		"aud is another client":         signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"aud": "other-client"})),
		"aud array without this client": signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"aud": []string{"a", "b"}})),
		"aud missing":                   signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"aud": nil})),
		// case 2
		"iss is another issuer":    signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"iss": "https://evil.example"})),
		"iss with a trailing path": signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"iss": up.issuer + "/tenant"})),
		// case 3
		"expired beyond the skew":       signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"exp": now.Add(-10 * time.Minute).Unix(), "iat": now.Add(-time.Hour).Unix()})),
		"exp missing":                   signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"exp": nil})),
		"nbf in the future beyond skew": signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(map[string]any{"nbf": now.Add(10 * time.Minute).Unix()})),
		// case 4
		"signed by a key not in the JWKS": signUpstream(t, jwtlib.SigningMethodRS256, stranger, "k1", claims(nil)),
		"stranger key, no kid, two keys":  signUpstream(t, jwtlib.SigningMethodRS256, stranger, "", claims(nil)),
		"alg none":                        unsigned("none"),
		"alg NONE":                        unsigned("NONE"),
		"HS256 keyed with the JWKS modulus": signUpstream(t, jwtlib.SigningMethodHS256,
			[]byte(new(big.Int).Set(k1.N).String()), "k1", claims(nil)),
		"HS256 keyed with the JWKS n value": signUpstream(t, jwtlib.SigningMethodHS256,
			[]byte(strings.Split(strings.Split(rsaPublicJWK(k1, "k1"), `"n":"`)[1], `"`)[0]), "k1", claims(nil)),
		"tampered payload": func() string {
			good := strings.Split(signUpstream(t, jwtlib.SigningMethodRS256, k1, "k1", claims(nil)), ".")
			evil := strings.Split(signUpstream(t, jwtlib.SigningMethodRS256, stranger, "k1", claims(map[string]any{"sub": "victim"})), ".")
			return good[0] + "." + evil[1] + "." + good[2]
		}(),
	}
	for name, raw := range refused {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, validate(raw))
		})
	}

	t.Run("a token with no kid verifies when one published key signed it", func(t *testing.T) {
		assert.NoError(t, validate(signUpstream(t, jwtlib.SigningMethodRS256, k2, "", claims(nil))))
	})
}

// TestValidateOIDCToken_KeyRotation (TST-005 case 5): when the upstream
// rotates to a new key, a token under the new kid verifies after the JWKS is
// refetched once (go-oidc refetches on an unknown kid). The provider is not
// re-discovered (IDP-030 removed evict-and-rediscover), and a token under the
// retired key is refused once it is no longer published.
func TestValidateOIDCToken_KeyRotation(t *testing.T) {
	oldKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	newKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	up := newUpstreamOIDC(t, rsaPublicJWK(oldKey, "old"))
	claims := func() jwtlib.MapClaims {
		return jwtlib.MapClaims{"iss": up.issuer, "aud": "client", "sub": "ext-sub",
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
	}
	svc := &federationService{}
	validate := func(raw string) error {
		_, err := svc.validateOIDCToken(context.Background(), up.issuer, "client", raw)
		return err
	}

	require.NoError(t, validate(signUpstream(t, jwtlib.SigningMethodRS256, oldKey, "old", claims())))
	before := up.jwksFetch.Load()

	up.publish(rsaPublicJWK(newKey, "new"))
	// go-oidc hands a finished JWKS fetch to its waiters before it clears the
	// in-flight marker, so a verify landing in that instant reuses the old key
	// set; the next verify refetches. Production behaves the same way: the
	// rotated-in key verifies on retry, so allow a short retry window.
	rotated := signUpstream(t, jwtlib.SigningMethodRS256, newKey, "new", claims())
	require.Eventually(t, func() bool { return validate(rotated) == nil }, 5*time.Second, 20*time.Millisecond,
		"a token under the rotated-in key must verify")
	assert.Greater(t, up.jwksFetch.Load(), before, "the JWKS is refetched for the unknown kid")

	// The same hand-off runs the other way: the refetch that verified the new
	// key updates go-oidc's key cache only after it releases the waiter, so a
	// verify in that instant still reads the cached retired key. It is refused
	// once the cache holds the rotated set.
	retired := signUpstream(t, jwtlib.SigningMethodRS256, oldKey, "old", claims())
	require.Eventually(t, func() bool { return validate(retired) != nil }, 5*time.Second, 20*time.Millisecond,
		"the retired key is no longer trusted")
}
