package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-031: UserInfo must answer POST as well as GET, carry the RFC 6750
// challenge on a 401, and refuse a token that was not granted openid.

func TestUserInfoRoute_PostAndBearerChallenge(t *testing.T) {
	public := chi.NewRouter()
	OAuthPublicRoute(public,
		NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{}), NewOAuthConnectionsHandler(nil),
		NewOAuthTokenHandler(&mockOAuthTokenService{}, &dpop.NonceManager{}, nil),
		NewOAuthTokenExchangeHandler(&mockOAuthTokenExchangeService{}), NewOAuthConsentHandler(&mockOAuthConsentService{}),
		NewOAuthUserInfoHandler(), NewOAuthPARHandler(&mockOAuthPARService{}), NewOAuthDeviceHandler(&mockOAuthDeviceService{}),
		NewOAuthSessionHandler(&mockOAuthSessionService{}), NewOAuthCIBAHandler(&mockOAuthCIBAService{}),
		NewOAuthRegisterHandler(&mockOAuthRegisterService{}), nil, nil, nil, nil)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		w := httptest.NewRecorder()
		public.ServeHTTP(w, httptest.NewRequest(method, "/oauth/userinfo", nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code, method)
		// No credentials: RFC 6750 §3.1 challenge without an error code
		// (JWTAuthMiddleware sets it, TOK-018).
		assert.Contains(t, w.Header().Get("WWW-Authenticate"), "Bearer", method)
	}
}

func TestUserInfo_RequiresOpenIDScope(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/oauth/userinfo", nil)
	r = middleware.WithJWTClaims(r, &middleware.JWTClaims{Sub: "s", Scope: "api:read email"})
	r = middleware.WithAuthContext(r, &authctx.AuthContext{User: &User{UserUUID: uuid.New(), Email: "a@b.com"}})
	w := httptest.NewRecorder()

	NewOAuthUserInfoHandler().UserInfo(w, r)

	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Header().Get("WWW-Authenticate"), `error="insufficient_scope"`)
	var body map[string]string
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Equal(t, "insufficient_scope", body["error"])
	assert.Empty(t, body["email"])
}
