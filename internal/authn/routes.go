package authn

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// csrfWhenCookieAuthenticated applies CSRFMiddleware to requests that carry an
// auth or trusted-device cookie. A client that sends its refresh token in the
// body with no cookies is not exposed to CSRF and is left alone.
func csrfWhenCookieAuthenticated(next http.Handler) http.Handler {
	protected := middleware.CSRFMiddleware(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if extractAccessToken(r) != "" || extractRefreshToken(r) != "" || cookie.TrustedDeviceValue(r) != "" {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func publicAuthSurface(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(contextWithPublicAuthSurface(cookie.ContextWithDelivery(r.Context(), r.Header))))
	})
}

// AccountLinkConfirmRoute mounts the social-login account-link confirmation
// endpoint. It requires the caller to be authenticated as the existing account
// being linked (JWT + user context), so it is not part of the unauthenticated
// public auth surface.
func AccountLinkConfirmRoute(
	r chi.Router,
	handler *AccountLinkHandler,
	userService middleware.UserContextProvider,
	appCache *cache.Cache,
	rateLimitMiddleware ...middleware.Middleware,
) {
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(middleware.JWTAuthMiddleware)
		r.Use(middleware.UserContextMiddleware(userService, appCache))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		r.Post("/account-link/{token}/confirm", handler.Confirm)
	})
	// The pending link's upstream identity, for the browser that started the
	// sign-in (broker binding cookie); no session yet (IDP-003).
	r.Group(func(r chi.Router) {
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		r.Get("/account-link/{token}", handler.Describe)
	})
}

// Interactive authentication (login, registration, email verification, password
// recovery, SMS login) is served exclusively on the PUBLIC plane, so only the
// *PublicRoute builders below exist. The internal-plane twins that used to sit
// beside them — EmailVerificationRoute, ForgotPasswordRoute, LoginRoute,
// LoginMFAInternalRoute, ResetPasswordRoute, SMSLoginInternalRoute — were
// mounted by nothing after that move; they and their tenant-scoped handlers
// were near-identical copies of the public ones that still had to be kept in
// sync, so a fix applied to the live path could silently miss the copy. If the
// internal plane ever needs an interactive endpoint again, add it back as a
// thin scoping wrapper over the shared handler body, not as a second copy.

// EmailVerificationPublicRoute handles public email-verification routes
// (both operations require client_id and reject tenant_id).
// Mounted on the public surface (port 8081).
func EmailVerificationPublicRoute(r chi.Router, emailVerificationHandler *EmailVerificationHandler) {
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)

		r.Post("/email-verification/send", emailVerificationHandler.SendVerificationEmailPublic)
		r.Post("/email-verification/verify", emailVerificationHandler.VerifyEmailPublic)
	})
}

// ForgotPasswordPublicRoute handles public forgot password routes (requires client_id or tenant_id)
func ForgotPasswordPublicRoute(r chi.Router, forgotPasswordHandler *ForgotPasswordHandler) {
	// Apply stricter limits for auth endpoints (inherits global security middleware)
	r.Group(func(r chi.Router) {
		// Stricter request size limit for auth endpoints (1MB vs 10MB global)
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))

		// Stricter timeout for auth operations (30s vs 60s global)
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)

		// Public forgot password (with client_id or tenant_id)
		r.Post("/forgot-password", forgotPasswordHandler.ForgotPasswordPublic)
	})
}

// LoginPublicRoute handles public login routes (requires client_id or tenant_id)
func LoginPublicRoute(r chi.Router, loginHandler *LoginHandler) {
	// Apply stricter limits for auth endpoints (inherits global security middleware)
	r.Group(func(r chi.Router) {
		// Stricter request size limit for auth endpoints (1MB vs 10MB global)
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))

		// Stricter timeout for auth operations (30s vs 60s global)
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)

		// Public login (with client_id or tenant_id)
		r.Post("/login", loginHandler.LoginPublic)

		LoginMFAPublicRoute(r, loginHandler)

		// The tenant's enforced password policy applied to a candidate, so the
		// password checklist matches the server (UIX-113).
		r.Post("/password/check", loginHandler.PasswordCheckPublic)

		// Refresh endpoint — exchanges a refresh token for a new token set.
		// Refresh and logout act on ambient cookies, so a cookie-borne call
		// needs the CSRF double-submit like the self-service routes (AUN-012).
		r.With(csrfWhenCookieAuthenticated).Post("/refresh-token", loginHandler.RefreshToken)

		// Logout endpoint (clears cookies if they exist)
		r.With(csrfWhenCookieAuthenticated).Post("/logout", loginHandler.Logout)
	})
}

// LoginMFAPublicRoute mounts public login-MFA endpoints. Public MFA accepts
// exactly one public authentication context: client_id or tenant_id.
func LoginMFAPublicRoute(r chi.Router, loginHandler *LoginHandler) {
	r.Post("/login/mfa/verify", loginHandler.MFALoginVerifyPublic)
	r.Post("/login/mfa/send-sms", loginHandler.MFALoginSendSMSPublic)
	r.Post("/login/mfa/send-email-otp", loginHandler.MFALoginSendEmailOTPPublic)
	r.Post("/login/mfa/webauthn/begin", loginHandler.MFALoginWebAuthnBeginPublic)
}

// MagicLinkPublicRoute mounts public magic-link routes.
// `send` requires client_id or tenant_id. Mounted on the public surface (port 8081).
func MagicLinkPublicRoute(r chi.Router, magicLinkHandler *MagicLinkHandler) {
	magicLinkRoute(r, "/magic-link/send", magicLinkHandler.SendMagicLinkPublic)
}

// MagicLinkVerifyPublicRoute mounts the sign-in with a link, which takes its
// context from the signed link and is a credential check.
func MagicLinkVerifyPublicRoute(r chi.Router, magicLinkHandler *MagicLinkHandler) {
	magicLinkRoute(r, "/magic-link/verify", magicLinkHandler.VerifyMagicLink)
}

func magicLinkRoute(r chi.Router, path string, handler http.HandlerFunc) {
	r.With(
		middleware.RequestSizeLimitMiddleware(1024*1024),
		middleware.TimeoutMiddleware(30*time.Second),
		publicAuthSurface,
	).Post(path, handler)
}

// RegisterPublicRoute handles public register routes (requires client_id or tenant_id)
func RegisterPublicRoute(r chi.Router, registerHandler *RegisterHandler) {
	// Apply stricter limits for auth endpoints (inherits global security middleware)
	r.Group(func(r chi.Router) {
		// Stricter request size limit for auth endpoints (1MB vs 10MB global)
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))

		// Stricter timeout for auth operations (30s vs 60s global)
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)

		// Public registration (with client_id or tenant_id)
		r.Post("/register", registerHandler.RegisterPublic)

		// Public registration with invite
		r.Post("/register/invite", registerHandler.RegisterInvitePublic)
	})
}

// ResetPasswordPublicRoute handles public reset password routes (signed client_id or tenant_id)
func ResetPasswordPublicRoute(r chi.Router, resetPasswordHandler *ResetPasswordHandler) {
	// Apply stricter limits for auth endpoints (inherits global security middleware)
	r.Group(func(r chi.Router) {
		// Stricter request size limit for auth endpoints (1MB vs 10MB global)
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))

		// Stricter timeout for auth operations (30s vs 60s global)
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)

		// Public reset password (with signed client_id or tenant_id)
		r.Post("/reset-password", resetPasswordHandler.ResetPasswordPublic)
		// Which account the link resets, without spending it (UIX-113).
		r.Post("/reset-password/context", resetPasswordHandler.ResetPasswordContextPublic)
		// Forced password change from login, then the session (UIX-101).
		r.Post("/login/password-change", resetPasswordHandler.PasswordChangeLoginPublic)
	})
}

// SMSLoginPublicRoute mounts unauthenticated SMS one-time-code login endpoints
// for the public surface (port 8081). Requires client_id or tenant_id.
func SMSLoginPublicRoute(
	r chi.Router,
	smsLoginHandler *SMSLoginHandler,
) {
	r.Route("/sms-login", func(r chi.Router) {
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)
		// Send OTP to phone number (unauthenticated, client-scoped)
		r.Post("/send", smsLoginHandler.SendOTPPublic)
		// Verify OTP and obtain tokens (unauthenticated, client-scoped)
		r.Post("/verify", smsLoginHandler.VerifyOTPPublic)
	})
}

// RegistrationContextPublicRoute mounts the public signup-requirements read.
// Same unauthenticated public-auth surface as RegisterPublicRoute, so client
// resolution behaves identically on both.
func RegistrationContextPublicRoute(r chi.Router, handler *RegistrationContextHandler) {
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))
		r.Use(publicAuthSurface)

		r.Get("/registration_context", handler.GetPublic)
	})
}
