package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

type hostedSessionUserProvider struct{}

func (hostedSessionUserProvider) FindBySubAndClientID(_ context.Context, _, _ string) (*authctx.UserContext, error) {
	return &authctx.UserContext{
		User:   &authctx.AuthUser{UserID: 7, Status: "active"},
		Tenant: &authctx.AuthTenant{TenantID: 1},
	}, nil
}

func (hostedSessionUserProvider) ValidateAndTouch(context.Context, uuid.UUID, int64) error {
	return nil
}

type hostedSessionFirstParty map[string]bool

func (f hostedSessionFirstParty) IsFirstPartyClient(_ context.Context, id string) bool { return f[id] }

// OAU-001 / TOK-001: an access token a third-party client received from the
// OAuth token endpoint must not act as the user's login at the OP. Before the
// fix it got a code (or a consent challenge) from /authorize and could approve
// consent, device and CIBA requests as the user.
func TestOAuthPublicRoute_ClientTokenIsNotAnInteractiveSession(t *testing.T) {
	initTestJWTKeysService(t)
	jwt.SetAcceptedIssuers([]string{"https://auth.example.com"})
	t.Cleanup(jwt.ResetAcceptedIssuers)

	mint := func(clientID string, opts *jwt.AccessTokenOptions) string {
		tok, err := jwt.GenerateAccessTokenWithOptions("user-sub", "openid", "https://auth.example.com", clientID, clientID, "tenant", opts)
		require.NoError(t, err)
		return tok
	}
	// Minted through the same options every OAuth token endpoint uses.
	thirdPartyOpts := oauthAccessTokenOptions(nil, &Client{}, nil)
	thirdPartyOpts.SessionID = uuid.NewString()
	thirdPartyToken := mint("third-party-app", thirdPartyOpts)
	// The hosted login flows mint for the client the user signs in to, unmarked,
	// bound to the browser session.
	hostedSessionToken := mint("third-party-app", &jwt.AccessTokenOptions{SessionID: uuid.NewString()})

	var authorizeCalls, consentCalls int
	authzSvc := &mockOAuthAuthorizeService{
		authorizeFn: func(context.Context, OAuthAuthorizeRequestDTO, int64) (*OAuthAuthorizeResult, *apperror.OAuthError) {
			authorizeCalls++
			return &OAuthAuthorizeResult{RedirectURI: "https://app.example.com/cb?code=c"}, nil
		},
		handleConsentFn: func(context.Context, OAuthConsentDecisionDTO, int64) (*OAuthConsentDecisionResult, *apperror.OAuthError) {
			consentCalls++
			return &OAuthConsentDecisionResult{}, nil
		},
	}
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0", DialTimeout: 20 * time.Millisecond, ReadTimeout: 20 * time.Millisecond})
	router := chi.NewRouter()
	OAuthPublicRoute(
		router,
		NewOAuthAuthorizeHandler(authzSvc),
		NewOAuthConnectionsHandler(nil),
		NewOAuthTokenHandler(&mockOAuthTokenService{}, nil, nil),
		NewOAuthTokenExchangeHandler(&mockOAuthTokenExchangeService{}),
		NewOAuthConsentHandler(&mockOAuthConsentService{}),
		NewOAuthUserInfoHandler(),
		NewOAuthPARHandler(&mockOAuthPARService{}),
		NewOAuthDeviceHandler(&mockOAuthDeviceService{}),
		NewOAuthSessionHandler(&mockOAuthSessionService{}),
		NewOAuthCIBAHandler(&mockOAuthCIBAService{}),
		NewOAuthRegisterHandler(&mockOAuthRegisterService{}),
		hostedSessionUserProvider{},
		cache.New(rdb),
		hostedSessionFirstParty{},
		nil,
	)

	do := func(method, path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}

	t.Run("third-party token at /authorize gets login_required, never a code", func(t *testing.T) {
		authorizeCalls = 0
		w := do(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery(), "", thirdPartyToken)
		assert.Equal(t, 0, authorizeCalls)
		assert.Contains(t, w.Body.String(), "login_required")
	})

	for _, path := range []string{"/oauth/consent", "/oauth/device", "/oauth/device/deny", "/oauth/ciba/approve", "/oauth/ciba/deny", "/oauth/authorize/continue", "/oauth/broker/resume"} {
		t.Run("third-party token is refused at "+path, func(t *testing.T) {
			consentCalls = 0
			w := do(http.MethodPost, path, `{"challenge_id":"x","approved":true}`, thirdPartyToken)
			assert.Equal(t, http.StatusForbidden, w.Code)
			assert.Equal(t, 0, consentCalls)
		})
	}
	t.Run("third-party token is refused at GET /oauth/consent/grants", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, do(http.MethodGet, "/oauth/consent/grants", "", thirdPartyToken).Code)
	})

	t.Run("userinfo still accepts any client's token", func(t *testing.T) {
		assert.NotEqual(t, http.StatusForbidden, do(http.MethodGet, "/oauth/userinfo", "", thirdPartyToken).Code)
	})

	t.Run("hosted login session for an external app still authorizes", func(t *testing.T) {
		authorizeCalls = 0
		w := do(http.MethodGet, "/oauth/authorize?"+validAuthorizeQuery(), "", hostedSessionToken)
		assert.Equal(t, 1, authorizeCalls)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}
