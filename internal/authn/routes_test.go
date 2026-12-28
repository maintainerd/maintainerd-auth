package authn

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
)

// Every interactive-auth builder in this package is a *PublicRoute; the
// internal-plane twins this table used to also cover (EmailVerificationRoute,
// ForgotPasswordRoute, LoginRoute, ResetPasswordRoute, SMSLoginInternalRoute)
// were mounted by no router and are gone. A row here for a non-public builder
// means dead surface has come back.
func TestAuthnRoutes_RegisterEndpoints(t *testing.T) {
	tests := []struct {
		name     string
		register func(chi.Router)
		request  string
	}{
		{"email verification public", func(r chi.Router) {
			EmailVerificationPublicRoute(r, NewEmailVerificationHandler(&mockEmailVerificationService{}))
		}, "/email-verification/send"},
		{"forgot password public", func(r chi.Router) {
			ForgotPasswordPublicRoute(r, NewForgotPasswordHandler(&mockForgotPasswordService{}))
		}, "/forgot-password"},
		{"login public", func(r chi.Router) { LoginPublicRoute(r, NewLoginHandler(&mockLoginService{})) }, "/login"},
		{"login public refresh", func(r chi.Router) { LoginPublicRoute(r, NewLoginHandler(&mockLoginService{})) }, "/refresh-token"},
		{"login public mfa verify", func(r chi.Router) { LoginPublicRoute(r, NewLoginHandler(&mockLoginService{})) }, "/login/mfa/verify"},
		{"login public mfa send sms", func(r chi.Router) { LoginPublicRoute(r, NewLoginHandler(&mockLoginService{})) }, "/login/mfa/send-sms"},
		{"login public mfa send email otp", func(r chi.Router) {
			LoginPublicRoute(r, NewLoginHandler(&mockLoginService{}))
		}, "/login/mfa/send-email-otp"},
		{"login public mfa webauthn begin", func(r chi.Router) {
			LoginPublicRoute(r, NewLoginHandler(&mockLoginService{}))
		}, "/login/mfa/webauthn/begin"},
		{"magic link public", func(r chi.Router) { MagicLinkPublicRoute(r, NewMagicLinkHandler(&mockMagicLinkService{})) }, "/magic-link/send"},
		{"magic link verify public", func(r chi.Router) { MagicLinkVerifyPublicRoute(r, NewMagicLinkHandler(&mockMagicLinkService{})) }, "/magic-link/verify"},
		{"register public", func(r chi.Router) {
			RegisterPublicRoute(r, NewRegisterHandler(&mockRegisterService{}))
		}, "/register"},
		{"register public invite", func(r chi.Router) {
			RegisterPublicRoute(r, NewRegisterHandler(&mockRegisterService{}))
		}, "/register/invite"},
		{"reset password public", func(r chi.Router) { ResetPasswordPublicRoute(r, NewResetPasswordHandler(&mockResetPasswordService{})) }, "/reset-password"},
		{"sms login public", func(r chi.Router) { SMSLoginPublicRoute(r, NewSMSLoginHandler(&mockSMSLoginService{})) }, "/sms-login/send"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := chi.NewRouter()
			tt.register(router)

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, tt.request, nil))

			assert.NotEqual(t, http.StatusNotFound, w.Code)
		})
	}
}

// AUN-012: refresh and logout riding on the auth cookies need the CSRF
// double-submit; a body-token refresh with no cookies does not.
func TestLoginPublicRoute_CookieRefreshAndLogoutRequireCSRF(t *testing.T) {
	router := chi.NewRouter()
	LoginPublicRoute(router, NewLoginHandler(&mockLoginService{}))
	send := func(path string, cookies []*http.Cookie, csrfHeader string) int {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"refresh_token":"rt"}`))
		r.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			r.AddCookie(c)
		}
		if csrfHeader != "" {
			r.Header.Set("X-CSRF-Token", csrfHeader)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}
	auth := []*http.Cookie{{Name: "__Host-access_token", Value: "at"}, {Name: "__Secure-refresh_token", Value: "rt"}}
	withCSRF := append([]*http.Cookie{{Name: "__Host-csrf", Value: "c1"}}, auth...)

	for _, path := range []string{"/logout", "/refresh-token"} {
		assert.Equal(t, http.StatusForbidden, send(path, auth, ""), path+" with cookies and no CSRF token")
		assert.NotEqual(t, http.StatusForbidden, send(path, withCSRF, "c1"), path+" with a matching CSRF token")
		assert.NotEqual(t, http.StatusForbidden, send(path, nil, ""), path+" without cookies")
	}
}
