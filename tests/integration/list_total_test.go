//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/tests/integration/harness"
)

// TestListTotal_IncludeTotalFalseOmitsTheCount (D2): a real list endpoint
// keeps total and total_pages by default (the console relies on them) and
// leaves both out with include_total=false; a bad value is a 400.
func TestListTotal_IncludeTotalFalseOmitsTheCount(t *testing.T) {
	_, op := operator(t)
	list := func(query string) (int, map[string]json.RawMessage) {
		t.Helper()
		code, body, err := harness.Do(http.MethodGet, env.Internal.URL+"/api/v1/roles"+query, op, nil)
		require.NoError(t, err)
		var page map[string]json.RawMessage
		if code == http.StatusOK {
			require.NoError(t, json.Unmarshal(unwrap(body), &page), string(body))
		}
		return code, page
	}

	code, page := list("?page=1&limit=5")
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, page, "total")
	assert.Contains(t, page, "total_pages")

	code, page = list("?page=1&limit=5&include_total=false")
	require.Equal(t, http.StatusOK, code)
	assert.NotContains(t, page, "total")
	assert.NotContains(t, page, "total_pages")
	assert.Contains(t, page, "rows")
	assert.JSONEq(t, "5", string(page["limit"]))

	code, _ = list("?include_total=maybe")
	assert.Equal(t, http.StatusBadRequest, code)
}
