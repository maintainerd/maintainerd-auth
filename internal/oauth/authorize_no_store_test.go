package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
)

// OAU-033: a response carrying an authorization code must not be cacheable.
// Fixed by the response writer's default no-store (PLT-032); pinned here.
func TestAuthorize_CodeResponseIsNoStore(t *testing.T) {
	h := NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{
		authorizeFn: func(context.Context, OAuthAuthorizeRequestDTO, int64) (*OAuthAuthorizeResult, *apperror.OAuthError) {
			return &OAuthAuthorizeResult{RedirectURI: "https://app.example.com/cb?code=abc"}, nil
		},
	})
	r := withUser(httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery(), nil))
	w := httptest.NewRecorder()
	h.Authorize(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.Equal(t, "no-cache", w.Header().Get("Pragma"))
}
