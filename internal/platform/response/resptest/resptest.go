// Package resptest holds the handler-test assertion for the standard JSON
// envelope written by package response (TST-027 case 7). It is imported by
// _test.go files only.
package resptest

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AssertEnvelope checks a success response in full: the status, the JSON and
// no-store headers, success=true, and that the envelope's data equals
// wantData after a JSON round trip (so a field the handler dropped, renamed or
// added shows up as a diff, not just a status code).
func AssertEnvelope(t testing.TB, rr *httptest.ResponseRecorder, status int, wantData any) {
	t.Helper()
	require.Equal(t, status, rr.Code, rr.Body.String())
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &env), rr.Body.String())
	assert.True(t, env.Success, "success must be true: %s", rr.Body.String())
	want, err := json.Marshal(wantData)
	require.NoError(t, err)
	if string(want) == "null" {
		assert.Empty(t, env.Data, "no data expected")
		return
	}
	assert.JSONEq(t, string(want), string(env.Data))
}
