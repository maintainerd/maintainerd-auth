package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-015: protocol endpoints must answer failures in the RFC 6749 §5.2 shape
// ({"error": "<code>", "error_description": "…"}), never the app envelope.
func assertOAuthErrorBody(t *testing.T, w *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	assert.Equal(t, wantStatus, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body), "body: %q", w.Body.String())
	assert.Equal(t, wantCode, body["error"], "body: %s", w.Body.String())
	assert.NotEmpty(t, body["error_description"])
	assert.NotContains(t, body, "success")
}

func newProtocolTestRouter(device OAuthDeviceService, ciba OAuthCIBAService) *chi.Mux {
	router := chi.NewRouter()
	OAuthPublicRoute(
		router,
		NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{}),
		NewOAuthConnectionsHandler(nil),
		NewOAuthTokenHandler(&mockOAuthTokenService{}, nil, nil),
		NewOAuthTokenExchangeHandler(&mockOAuthTokenExchangeService{}),
		NewOAuthConsentHandler(&mockOAuthConsentService{}),
		NewOAuthUserInfoHandler(),
		NewOAuthPARHandler(&mockOAuthPARService{}),
		NewOAuthDeviceHandler(device),
		NewOAuthSessionHandler(&mockOAuthSessionService{}),
		NewOAuthCIBAHandler(ciba),
		NewOAuthRegisterHandler(&mockOAuthRegisterService{}),
		nil, nil, nil, nil,
	)
	return router
}

func badFormPost(target string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, target, errReader{})
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestProtocolEndpoints_FailuresUseOAuthErrorShape(t *testing.T) {
	cases := []struct {
		name  string
		serve func(http.ResponseWriter, *http.Request)
		req   *http.Request
	}{
		{"authorize validation", NewOAuthAuthorizeHandler(&mockOAuthAuthorizeService{}).Authorize,
			httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)},
		{"par form", NewOAuthPARHandler(&mockOAuthPARService{}).Push, badFormPost("/oauth/par")},
		{"par validation", NewOAuthPARHandler(&mockOAuthPARService{}).Push, formPost(t, "/oauth/par", url.Values{})},
		{"device_authorization form", NewOAuthDeviceHandler(&mockOAuthDeviceService{}).Authorize, badFormPost("/oauth/device_authorization")},
		{"device_authorization validation", NewOAuthDeviceHandler(&mockOAuthDeviceService{}).Authorize, formPost(t, "/oauth/device_authorization", url.Values{})},
		{"device token validation", NewOAuthDeviceHandler(&mockOAuthDeviceService{}).ExchangeDeviceToken, formPost(t, "/oauth/token", url.Values{})},
		{"ciba form", NewOAuthCIBAHandler(&mockOAuthCIBAService{}).Initiate, badFormPost("/oauth/ciba")},
		{"ciba validation", NewOAuthCIBAHandler(&mockOAuthCIBAService{}).Initiate, formPost(t, "/oauth/ciba", url.Values{})},
		{"ciba token validation", NewOAuthCIBAHandler(&mockOAuthCIBAService{}).ExchangeToken, formPost(t, "/oauth/token", url.Values{})},
		{"end_session form", NewOAuthSessionHandler(&mockOAuthSessionService{}).EndSession, badFormPost("/oauth/end_session")},
		{"backchannel form", NewOAuthSessionHandler(&mockOAuthSessionService{}).BackchannelLogout, badFormPost("/oauth/logout/backchannel")},
		{"backchannel validation", NewOAuthSessionHandler(&mockOAuthSessionService{}).BackchannelLogout, formPost(t, "/oauth/logout/backchannel", url.Values{})},
		{"token dispatcher form", newProtocolTestRouter(&mockOAuthDeviceService{}, &mockOAuthCIBAService{}).ServeHTTP, badFormPost("/oauth/token")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.serve(w, tc.req)
			assertOAuthErrorBody(t, w, http.StatusBadRequest, "invalid_request")
		})
	}
}

// RFC 6749 §2.3.1 lets a client authenticate with HTTP Basic only; body
// client_id must not be demanded before the credentials are read.
func TestProtocolEndpoints_AcceptBasicAuthWithoutBodyClientID(t *testing.T) {
	basic := func(r *http.Request) *http.Request { r.SetBasicAuth("app", "secret"); return r }
	wantCreds := OAuthClientCredentials{ClientID: "app", ClientSecret: "secret"}

	t.Run("device_authorization", func(t *testing.T) {
		svc := &mockOAuthDeviceService{authorizeFn: func(_ context.Context, req OAuthDeviceAuthorizationRequestDTO, creds OAuthClientCredentials) (*OAuthDeviceAuthorizationResponseDTO, *apperror.OAuthError) {
			assert.Equal(t, wantCreds, creds)
			assert.Equal(t, "app", req.ClientID)
			return &OAuthDeviceAuthorizationResponseDTO{DeviceCode: "dc"}, nil
		}}
		w := httptest.NewRecorder()
		NewOAuthDeviceHandler(svc).Authorize(w, basic(formPost(t, "/oauth/device_authorization", url.Values{"scope": {"openid"}})))
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})

	t.Run("device token", func(t *testing.T) {
		svc := &mockOAuthDeviceService{exchangeTokenFn: func(_ context.Context, req OAuthDeviceTokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError) {
			assert.Equal(t, wantCreds, creds)
			assert.Equal(t, "app", req.ClientID)
			return nil, &apperror.OAuthError{Code: "authorization_pending", Description: "pending", StatusCode: http.StatusBadRequest}
		}}
		w := httptest.NewRecorder()
		NewOAuthDeviceHandler(svc).ExchangeDeviceToken(w, basic(formPost(t, "/oauth/token", url.Values{"device_code": {"dc"}})))
		assertOAuthErrorBody(t, w, http.StatusBadRequest, "authorization_pending")
	})

	t.Run("ciba", func(t *testing.T) {
		svc := &mockOAuthCIBAService{initiateFn: func(_ context.Context, req OAuthCIBARequestDTO, creds OAuthClientCredentials) (*OAuthCIBAResponseDTO, *apperror.OAuthError) {
			assert.Equal(t, wantCreds, creds)
			assert.Equal(t, "app", req.ClientID)
			return &OAuthCIBAResponseDTO{AuthReqID: "ar"}, nil
		}}
		w := httptest.NewRecorder()
		NewOAuthCIBAHandler(svc).Initiate(w, basic(formPost(t, "/oauth/ciba", url.Values{"scope": {"openid"}, "login_hint": {"u@example.com"}})))
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})

	t.Run("ciba token", func(t *testing.T) {
		svc := &mockOAuthCIBAService{exchangeTokenFn: func(_ context.Context, req OAuthCIBATokenRequestDTO, creds OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError) {
			assert.Equal(t, wantCreds, creds)
			assert.Equal(t, "app", req.ClientID)
			return &OAuthTokenResponseDTO{AccessToken: "at", TokenType: "Bearer"}, nil
		}}
		w := httptest.NewRecorder()
		NewOAuthCIBAHandler(svc).ExchangeToken(w, basic(formPost(t, "/oauth/token", url.Values{"auth_req_id": {"ar"}})))
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})
}

// RFC 6749 §3.2: token parameters travel in the body. A grant_type in the query
// string must not route a request to another grant's handler.
func TestOAuthPublicRoute_TokenDispatchIgnoresQueryGrantType(t *testing.T) {
	called := false
	device := &mockOAuthDeviceService{exchangeTokenFn: func(context.Context, OAuthDeviceTokenRequestDTO, OAuthClientCredentials) (*OAuthTokenResponseDTO, *apperror.OAuthError) {
		called = true
		return &OAuthTokenResponseDTO{AccessToken: "at"}, nil
	}}
	body := url.Values{"device_code": {"dc"}, "client_id": {"app"}}
	r := httptest.NewRequest(http.MethodPost, "/oauth/token?grant_type="+url.QueryEscape("urn:ietf:params:oauth:grant-type:device_code"), strings.NewReader(body.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	newProtocolTestRouter(device, &mockOAuthCIBAService{}).ServeHTTP(w, r)

	assert.False(t, called, "query grant_type must not select the device grant")
}

// RFC 9449 §5: a bad DPoP proof is error code invalid_dpop_proof, not
// invalid_request with the code buried in the description.
func TestOAuthTokenHandler_InvalidDPoPProofErrorCode(t *testing.T) {
	r := formReq(t, "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {"c"}, "client_id": {"app"}})
	r.Header.Set("DPoP", "not-a-valid-proof")
	w := httptest.NewRecorder()

	NewOAuthTokenHandler(&mockOAuthTokenService{}, nil, nil).Token(w, r)

	assertOAuthErrorBody(t, w, http.StatusBadRequest, "invalid_dpop_proof")
}
