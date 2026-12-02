package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-030: discovery advertised request objects by reference, omitted CIBA's
// required delivery modes from the OIDC document, and listed fewer scopes than
// the server grants by default.
func TestDiscovery_MetadataMatchesBehaviour(t *testing.T) {
	h := NewOAuthDiscoveryHandler(nil)
	for _, tc := range []struct {
		name  string
		serve http.HandlerFunc
	}{
		{"openid-configuration", h.Discovery},
		{"oauth-authorization-server", h.AuthorizationServerMetadata},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.serve(w, httptest.NewRequest(http.MethodGet, "/.well-known/x", nil))
			var doc map[string]any
			require.NoError(t, json.NewDecoder(w.Body).Decode(&doc))

			assert.ElementsMatch(t, []any{"openid", "profile", "email", "phone", "address", "offline_access"}, doc["scopes_supported"])
			assert.Equal(t, []any{"poll"}, doc["backchannel_token_delivery_modes_supported"])
			if v, ok := doc["request_uri_parameter_supported"]; ok {
				assert.Equal(t, false, v, "only PAR URNs are accepted, not RP-hosted request objects")
			}
		})
	}
}
