//go:build e2e

package e2e_test

import (
	"net/http"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClientURIs_ReplaceIsAtomic (UIX-003): PUT /clients/{uuid}/uris sets the
// URI set in one write. An invalid entry refuses the whole request and leaves
// the stored set as it was; a valid one replaces it and keeps listed rows.
func TestClientURIs_ReplaceIsAtomic(t *testing.T) {
	adm, op := admin(t)
	spa := registerClient(t, op, adm, clientSpec{
		name: "uris-replace", clientType: "spa", authMethod: "none",
		grants: []string{"authorization_code"}, scopes: []string{"openid"},
		redirectURIs: []string{"https://app.uris-example.test/cb"},
		logoutURIs:   []string{"https://app.uris-example.test/bye"},
	})
	a := newAgent(t)
	path := internal("/api/v1/clients/" + spa.UUID + "/uris")

	stored := func() map[string][]string {
		res := a.do(http.MethodGet, path, op, nil)
		require.Equal(t, http.StatusOK, res.status, string(res.body))
		var out struct {
			URIs []struct{ URI, Type string } `json:"uris"`
		}
		res.decode(t, &out)
		got := map[string][]string{}
		for _, u := range out.URIs {
			got[u.Type] = append(got[u.Type], u.URI)
		}
		for _, v := range got {
			sort.Strings(v)
		}
		return got
	}
	before := stored()

	res := a.do(http.MethodPut, path, op, map[string]any{
		"redirect_uri": []string{"https://app.uris-example.test/cb", "http://insecure.uris-example.test/cb"},
	})
	assert.Equal(t, http.StatusBadRequest, res.status, string(res.body))
	assert.Equal(t, before, stored(), "a refused replace changes nothing")

	res = a.do(http.MethodPut, path, op, map[string]any{
		"redirect_uri":    []string{"https://app.uris-example.test/cb", "https://app.uris-example.test/cb2"},
		"cors_origin_uri": []string{"https://app.uris-example.test"},
	})
	require.Equal(t, http.StatusOK, res.status, string(res.body))
	assert.Equal(t, map[string][]string{
		"redirect_uri":    {"https://app.uris-example.test/cb", "https://app.uris-example.test/cb2"},
		"cors_origin_uri": {"https://app.uris-example.test"},
		"logout_uri":      {"https://app.uris-example.test/bye"},
	}, stored(), "listed types replaced, the logout type untouched")
}
