package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-013: once client_id and redirect_uri are known good, an authorization
// error belongs to the client at its redirect_uri (RFC 6749 §4.1.2.1), and
// prompt=none must never show a login page.

func TestAuthorize_ErrorsAfterRedirectValidationGoToTheClient(t *testing.T) {
	db, _ := newMockDB(t)
	svc := newOAuthAuthorizeSvc(db,
		&mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return activeClient(), nil }},
		&mockClientURIRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthConsentGrantRepo{}, &mockOAuthConsentChallRepo{}, &mockAuthEventService{})

	req := validAuthorizeRequest()
	req.Scope = "openid not-allowed-scope"
	_, oerr := svc.Authorize(context.Background(), req, 1, 1)
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_scope", oerr.Code)
	assert.Contains(t, oerr.RedirectTo, "https://example.com/callback?")
	assert.Contains(t, oerr.RedirectTo, "error=invalid_scope")
	assert.Contains(t, oerr.RedirectTo, "state=state123")
	assert.Contains(t, oerr.RedirectTo, "iss=https%3A%2F%2Fauth.example.com", "RFC 9207: an error names its issuer too")

	bad := validAuthorizeRequest()
	bad.RedirectURI = "https://evil.example.net/cb"
	_, oerr = svc.Authorize(context.Background(), bad, 1, 1)
	require.NotNil(t, oerr)
	assert.Empty(t, oerr.RedirectTo, "an unregistered redirect_uri never receives anything")
}

func TestAuthorizeHandler_PromptNoneWithoutSessionReturnsToTheClient(t *testing.T) {
	h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{})
	r := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery()+"&prompt=none", nil)
	w := httptest.NewRecorder()
	h.Authorize(w, r)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data OAuthAuthorizeResponseDTO `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Contains(t, body.Data.RedirectURI, "https://app.example.com/cb?")
	assert.Contains(t, body.Data.RedirectURI, "error=login_required")
	assert.Contains(t, body.Data.RedirectURI, "state=abc")
}
