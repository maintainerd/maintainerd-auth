//go:build e2e

package e2e_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDiscovery_AdvertisesOnlyWhatIsServed (TST-016 cases 2 and 4, TST-014
// case 2): both metadata documents name the issuer the tokens carry, publish a
// non-empty JWKS, advertise the code flow only (no implicit or hybrid response
// types, so no conformance plan for them applies), and do not advertise
// registration on the public host, where it is not mounted.
func TestDiscovery_AdvertisesOnlyWhatIsServed(t *testing.T) {
	a := newAgent(t)
	for _, path := range []string{"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server"} {
		t.Run(path, func(t *testing.T) {
			res := a.do(http.MethodGet, pub(path), "", nil)
			require.Equal(t, http.StatusOK, res.status, string(res.body))
			var doc map[string]any
			require.NoError(t, json.Unmarshal(res.body, &doc))
			assert.Equal(t, env.Public.URL, doc["issuer"])
			assert.ElementsMatch(t, []any{"code"}, doc["response_types_supported"], "implicit/hybrid must not be advertised")
			assert.NotContains(t, doc, "registration_endpoint")
			if pkce, ok := doc["code_challenge_methods_supported"].([]any); ok {
				assert.Equal(t, []any{"S256"}, pkce, "plain PKCE is not offered")
			}

			jwksURI, _ := doc["jwks_uri"].(string)
			require.NotEmpty(t, jwksURI)
			res = a.do(http.MethodGet, jwksURI, "", nil)
			require.Equal(t, http.StatusOK, res.status)
			var jwks struct {
				Keys []map[string]any `json:"keys"`
			}
			require.NoError(t, json.Unmarshal(res.body, &jwks))
			require.NotEmpty(t, jwks.Keys)
			for _, k := range jwks.Keys {
				assert.NotContains(t, k, "d", "a private RSA member must never be published")
			}
		})
	}
}
