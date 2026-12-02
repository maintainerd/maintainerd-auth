package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-010: a PAR request_uri is single-use, and redeeming it before login left
// the post-login re-run of /authorize with "request_uri not found or already
// used". With no session, the pushed request must be persisted as a
// browser-bound pending request whose request_id the login resumes.
func TestOAuthAuthorizeHandler_PARWithoutSessionPersistsTheRequest(t *testing.T) {
	var persisted *OAuthAuthorizeRequestDTO
	svc := &mockOAuthAuthorizeService{
		prepareAuthSignupFn: func(_ context.Context, req OAuthAuthorizeRequestDTO) (string, string, *apperror.OAuthError) {
			persisted = &req
			return "req-123", "binding-secret", nil
		},
	}
	h := NewOAuthAuthorizeHandler(svc)
	h.AttachPARService(&stubPARService{})

	r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=my-client&request_uri=urn:ietf:params:oauth:request-uri:abc", nil)
	w := httptest.NewRecorder()
	h.Authorize(w, r)

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	var body map[string]string
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Equal(t, "login_required", body["error"])
	assert.Equal(t, "req-123", body["request_id"])
	require.NotNil(t, persisted, "the pushed request must be persisted before login")
	assert.Equal(t, "pushed-state", persisted.State)
	assert.NotEmpty(t, w.Result().Cookies(), "the pending request is bound to this browser")
}
