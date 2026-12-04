package authn

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newLoginRequest(t *testing.T, method, url string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	r := httptest.NewRequest(method, url, &buf)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "Mozilla/5.0 (test)")
	return r
}

func withSecurityCtx(r *http.Request) *http.Request {
	ctx := r.Context()
	ctx = context.WithValue(ctx, middleware.ClientIPKey, "127.0.0.1")
	ctx = context.WithValue(ctx, middleware.UserAgentKey, "Mozilla/5.0 (test)")
	ctx = context.WithValue(ctx, middleware.RequestIDKey, "req-001")
	return r.WithContext(ctx)
}

// withNonStringSecurityCtx injects a non-string value at ClientIPKey so that
// the v.(string) type assertion inside extractSecurityContext returns ok=false,
// covering the `return ""` fallback branch (line 41).
func withNonStringSecurityCtx(r *http.Request) *http.Request {
	ctx := context.WithValue(r.Context(), middleware.ClientIPKey, 42) // int, not string
	ctx = context.WithValue(ctx, middleware.UserAgentKey, "Mozilla/5.0 (test)")
	ctx = context.WithValue(ctx, middleware.RequestIDKey, "req-999")
	return r.WithContext(ctx)
}

// ---------------------------------------------------------------------------
// extractSecurityContext
// ---------------------------------------------------------------------------

func TestExtractSecurityContext_NonStringValue(t *testing.T) {
	// Calling LoginPublic (which uses extractSecurityContext) with a non-string
	// value at ClientIPKey triggers the ok==false branch → strVal returns "".
	// The handler continues normally; we just care that no panic occurs and the
	// request is processed (the mock returns nil, but nil-check prevents panic).
	h := NewLoginHandler(&mockLoginService{})
	r := withNonStringSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login",
		map[string]string{"username": "u", "password": "p"}))
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	// Service returns nil (mock), handler returns 500 rather than panicking
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// ---------------------------------------------------------------------------
// LoginPublic
// ---------------------------------------------------------------------------

func TestLoginHandler_LoginPublic_BodyValidationError(t *testing.T) {
	// Valid JSON that fails LoginRequestDTO.Validate() (empty username → Required fails)
	// covers lines 113-128.
	h := NewLoginHandler(&mockLoginService{})
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login?client_id=c1",
		map[string]string{"username": "", "password": "pass1"}))
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLoginHandler_LoginPublic_MissingClientID(t *testing.T) {
	// client_id and tenant_id are now optional. The mock returns nil, and the
	// handler returns 500 rather than panicking.
	h := NewLoginHandler(&mockLoginService{})
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login", map[string]string{
		"username": "user1", "password": "pass1",
	}))
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLoginHandler_LoginPublic_EmptyUserAgent(t *testing.T) {
	h := NewLoginHandler(&mockLoginService{})
	r := httptest.NewRequest(http.MethodPost, "/public/login?client_id=c1",
		bytes.NewBufferString(`{"username":"u","password":"p"}`))
	r.Header.Set("Content-Type", "application/json")
	// no User-Agent — ValidateUserAgent returns false
	ctx := context.WithValue(r.Context(), middleware.ClientIPKey, "127.0.0.1")
	ctx = context.WithValue(ctx, middleware.UserAgentKey, "")
	ctx = context.WithValue(ctx, middleware.RequestIDKey, "req-002")
	r = r.WithContext(ctx)
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLoginHandler_LoginPublic_InvalidBody(t *testing.T) {
	h := NewLoginHandler(&mockLoginService{})
	r := httptest.NewRequest(http.MethodPost, "/public/login?client_id=c1",
		bytes.NewBufferString(`not-json`))
	r.Header.Set("Content-Type", "application/json")
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLoginHandler_LoginPublic_ServiceError(t *testing.T) {
	svc := &mockLoginService{
		loginPublicFn: func(u, p string, c, tn *string) (*LoginResponseDTO, error) {
			return nil, errUnauthorized
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login?client_id=c1",
		map[string]string{"username": "user1", "password": "pass1"}))
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestLoginHandler_LoginPublic_Success(t *testing.T) {
	svc := &mockLoginService{
		loginPublicFn: func(u, p string, c, tn *string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{AccessToken: "tok"}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login?client_id=c1",
		map[string]string{"username": "user1", "password": "pass1"}))
	w := httptest.NewRecorder()
	h.LoginPublic(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

func TestLoginHandler_LoginPublic_MFARequired(t *testing.T) {
	svc := &mockLoginService{
		loginPublicFn: func(u, p string, c, tn *string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{MFARequired: true}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login?client_id=c1",
		map[string]string{"username": "user1", "password": "pass1"}))
	w := httptest.NewRecorder()

	h.LoginPublic(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "MFA verification required")
}

func TestLoginHandler_LoginPublic_PasswordChangeRequired(t *testing.T) {
	svc := &mockLoginService{
		loginPublicFn: func(u, p string, c, tn *string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{RequirePasswordChange: true}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/public/login?client_id=c1",
		map[string]string{"username": "user1", "password": "pass1"}))
	w := httptest.NewRecorder()

	h.LoginPublic(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "Password change required")
}

// AUN-022: after MFA a flagged user gets the change ticket, not cookies.
func TestLoginHandler_MFALoginVerifyPublic_PasswordChangeRequired(t *testing.T) {
	svc := &mockLoginService{
		completeMFALoginFn: func(string, string, string, []byte, *string, *string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{RequirePasswordChange: true, PasswordChangeParams: map[string]string{"token": "t"}}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := newLoginRequest(t, http.MethodPost, "/login/mfa/verify?client_id=c1", MFALoginVerifyRequestDTO{
		ChallengeToken: "challenge", Method: "totp", Code: "123456",
	})
	r.Header.Set("X-Token-Delivery", "cookie")
	w := httptest.NewRecorder()

	h.MFALoginVerifyPublic(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "Password change required")
	assert.Contains(t, w.Body.String(), "password_change_params")
	assert.Empty(t, w.Result().Cookies(), "no auth cookies before the change")
}

func TestLoginHandler_MFALoginVerifyPublic_RejectsTenantID(t *testing.T) {
	called := false
	svc := &mockLoginService{
		completeMFALoginFn: func(challengeToken, method, code string, assertion []byte, clientID, tenantID *string) (*LoginResponseDTO, error) {
			called = true
			return &LoginResponseDTO{AccessToken: "tok"}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := newLoginRequest(t, http.MethodPost, "/login/mfa/verify?tenant_id=tenant-a", MFALoginVerifyRequestDTO{
		ChallengeToken: "challenge",
		Method:         "totp",
		Code:           "123456",
	})
	w := httptest.NewRecorder()

	h.MFALoginVerifyPublic(w, r)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.False(t, called)
}

// ---------------------------------------------------------------------------
// Logout
// ---------------------------------------------------------------------------

func TestLoginHandler_Logout_Success(t *testing.T) {
	h := NewLoginHandler(&mockLoginService{})
	r := withSecurityCtx(httptest.NewRequest(http.MethodPost, "/logout", nil))
	w := httptest.NewRecorder()
	h.Logout(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestLoginHandler_Logout_WithAccessTokenCookie(t *testing.T) {
	called := false
	svc := &mockLoginService{
		logoutFn: func(ctx context.Context, accessToken string) error {
			called = true
			assert.Equal(t, "cookie-token", accessToken)
			return nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(httptest.NewRequest(http.MethodPost, "/logout", nil))
	r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: "cookie-token"})
	w := httptest.NewRecorder()

	h.Logout(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, called)
}

func TestLoginHandler_Logout_ServiceError(t *testing.T) {
	svc := &mockLoginService{
		logoutFn: func(ctx context.Context, accessToken string) error {
			return assert.AnError
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(httptest.NewRequest(http.MethodPost, "/logout", nil))
	r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: "cookie-token"})
	w := httptest.NewRecorder()

	h.Logout(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Result().Cookies(), "cookies should still be cleared on service error")
}

func TestExtractAccessToken_WithCookie(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: "cookie-token"})

	assert.Equal(t, "cookie-token", extractAccessToken(r))
}

// ---------------------------------------------------------------------------
// Login (internal)
// ---------------------------------------------------------------------------

func TestLoginHandler_RefreshToken_MissingToken(t *testing.T) {
	h := NewLoginHandler(&mockLoginService{})
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", nil))
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestLoginHandler_RefreshToken_FromBody(t *testing.T) {
	var gotToken, gotSession string
	svc := &mockLoginService{
		refreshTokenFn: func(refreshToken, sessionID string) (*LoginResponseDTO, error) {
			gotToken, gotSession = refreshToken, sessionID
			return &LoginResponseDTO{AccessToken: "new-access", RefreshToken: "new-refresh"}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", RefreshTokenRequestDTO{RefreshToken: "rt-123"}))
	r.Header.Set("X-Session-ID", "sess-abc")
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-123", gotToken)
	assert.Equal(t, "sess-abc", gotSession) // X-Session-ID forwarded
}

func TestLoginHandler_RefreshToken_FromCookie(t *testing.T) {
	var gotToken string
	svc := &mockLoginService{
		refreshTokenFn: func(refreshToken, sessionID string) (*LoginResponseDTO, error) {
			gotToken = refreshToken
			return &LoginResponseDTO{AccessToken: "new-access"}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", nil))
	r.AddCookie(&http.Cookie{Name: "__Secure-refresh_token", Value: "rt-cookie"})
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "rt-cookie", gotToken) // cookie used when body is empty
	// Rotation: the new tokens MUST be re-issued as cookies so the browser
	// replaces the now-revoked refresh cookie.
	assert.NotEmpty(t, w.Result().Cookies(), "rotated tokens must be set as cookies for cookie-mode refresh")
}

func TestLoginHandler_RefreshToken_BearerDoesNotSetCookies(t *testing.T) {
	svc := &mockLoginService{
		refreshTokenFn: func(_, _ string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{AccessToken: "a", RefreshToken: "r"}, nil
		},
	}
	h := NewLoginHandler(svc)
	// Bearer mode: token in body, no cookie, no X-Token-Delivery header.
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", RefreshTokenRequestDTO{RefreshToken: "rt"}))
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, w.Result().Cookies(), "bearer-mode refresh must not set cookies")
}

func TestLoginHandler_RefreshToken_ExplicitCookieDelivery(t *testing.T) {
	svc := &mockLoginService{
		refreshTokenFn: func(_, _ string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{AccessToken: "a", RefreshToken: "r"}, nil
		},
	}
	h := NewLoginHandler(svc)
	// Body token but client explicitly opts into cookie delivery.
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", RefreshTokenRequestDTO{RefreshToken: "rt"}))
	r.Header.Set("X-Token-Delivery", "cookie")
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Result().Cookies(), "X-Token-Delivery: cookie must set cookies")
}

func TestLoginHandler_RefreshToken_BodyTakesPrecedenceOverCookie(t *testing.T) {
	var gotToken string
	svc := &mockLoginService{
		refreshTokenFn: func(refreshToken, _ string) (*LoginResponseDTO, error) {
			gotToken = refreshToken
			return &LoginResponseDTO{AccessToken: "x"}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", RefreshTokenRequestDTO{RefreshToken: "from-body"}))
	r.AddCookie(&http.Cookie{Name: "__Secure-refresh_token", Value: "from-cookie"})
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "from-body", gotToken)
}

func TestLoginHandler_RefreshToken_ServiceError(t *testing.T) {
	svc := &mockLoginService{
		refreshTokenFn: func(_, _ string) (*LoginResponseDTO, error) {
			return nil, apperror.NewUnauthorized("invalid or expired refresh token")
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", RefreshTokenRequestDTO{RefreshToken: "rt"}))
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestLoginHandler_RefreshToken_Success(t *testing.T) {
	svc := &mockLoginService{
		refreshTokenFn: func(_, _ string) (*LoginResponseDTO, error) {
			return &LoginResponseDTO{AccessToken: "a", IDToken: "i", RefreshToken: "r"}, nil
		},
	}
	h := NewLoginHandler(svc)
	r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", RefreshTokenRequestDTO{RefreshToken: "rt"}))
	w := httptest.NewRecorder()
	h.RefreshToken(w, r)
	require.Equal(t, http.StatusOK, w.Code)
}
