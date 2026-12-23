package middleware

import (
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"net/http"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// bearerOrCookieTokenWithScheme also reports HOW the token was presented, which
// decides whether a sender-constrained token is acceptable (RFC 9449 §7.1).
// "DPoP" is accepted as a scheme here so a bound token reaches the binding check
// rather than looking like no token at all.
func bearerOrCookieTokenWithScheme(r *http.Request) (token, scheme string) {
	if authHeader := r.Header.Get("Authorization"); authHeader != "" {
		if parts := strings.SplitN(authHeader, " ", 2); len(parts) == 2 {
			switch strings.ToLower(parts[0]) {
			case "bearer", schemeDPoP:
				return parts[1], strings.ToLower(parts[0])
			}
		}
	}
	if v := cookie.AccessTokenFromRequest(r); v != "" {
		return v, "cookie"
	}
	return "", ""
}

// OptionalUserContextMiddleware populates the request AuthContext when a valid
// session (bearer token or access-token cookie) is present, but never rejects a
// request when one is absent or expired. It is used by session-aware endpoints
// such as GET /oauth/authorize, where the absence of a session means "render
// the login page" (login_required) rather than an outright 401.
//
// A bearer token outlives logout, so session revocation and the account status
// are re-checked as on the hard path; failing either is treated as no session.
//
// A valid token that is not the user's hosted login session (see
// isHostedLoginSession) is also treated as no session: it gets login_required,
// never a code or a consent challenge.
func OptionalUserContextMiddleware(userProvider UserContextProvider, appCache *cache.Cache, resolver FirstPartyClientResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only this middleware may authenticate the request. Whatever an
			// earlier layer attached is dropped first — MultiIssuerAuthMiddleware
			// leaves a federated principal for a foreign ID token, and every
			// "proceed unauthenticated" branch below used to pass it on, so a
			// foreign token drove /authorize with no login (TOK-005).
			r = WithAuthContext(r.WithContext(ContextWithJWTClaims(r.Context(), nil)), &authctx.AuthContext{})

			token, scheme := bearerOrCookieTokenWithScheme(r)
			if token == "" {
				next.ServeHTTP(w, r)
				return
			}

			// An ID token must not stand in for a session here either: this
			// middleware populates the same AuthContext the hard path does, and
			// GET /oauth/authorize skips the login screen on the strength of it.
			rawClaims, err := jwt.ValidateAccessTokenWithContext(r.Context(), token)
			if err != nil {
				// Expired, invalid, or not an access token — treat as unauthenticated.
				next.ServeHTTP(w, r)
				return
			}

			// A sender-constrained token presented without a valid proof is not a
			// session. Treating it as one here would reinstate exactly the bypass the
			// binding exists to close, on every session-aware endpoint.
			r, err = enforceDPoPBinding(r, scheme, token, rawClaims)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			claims := buildJWTClaims(r.Context(), rawClaims)
			if !isHostedLoginSession(r.Context(), claims, resolver) {
				next.ServeHTTP(w, r)
				return
			}
			ctx := ContextWithJWTClaims(r.Context(), claims)
			r = r.WithContext(ctx)

			uc := appCache.GetUserContext(ctx, claims.Sub, claims.ClientID)
			if uc == nil {
				loaded, lerr := userProvider.FindBySubAndClientID(ctx, claims.Sub, claims.ClientID)
				if lerr != nil || loaded == nil || loaded.User == nil {
					// Cannot resolve the user — proceed unauthenticated.
					next.ServeHTTP(w, r)
					return
				}
				appCache.SetUserContext(ctx, claims.Sub, claims.ClientID, loaded)
				uc = loaded
			}

			auth := &authctx.AuthContext{
				User:     uc.User,
				Tenant:   uc.Tenant,
				Provider: uc.Provider,
				Client:   uc.Client,
			}
			// A disabled account or a revoked/expired session is no session: the
			// same gates as UserContextMiddleware, but they mean login_required
			// here, never a code minted from a dead login (OAU-005).
			authed := WithAuthContext(r, auth)
			if u := uc.User; (u != nil && u.Status != "" && u.Status != shared.StatusActive) || !authTenantActive(uc.Tenant) || !claimTenantAgrees(claims, uc.Tenant) {
				next.ServeHTTP(w, r)
				return
			}
			if status, _ := checkSession(userProvider, authed); status != 0 {
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, authed)
		})
	}
}
