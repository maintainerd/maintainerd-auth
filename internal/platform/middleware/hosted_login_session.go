package middleware

import (
	"context"
	"net/http"

	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

// OAuthIssuedClaim is the private access-token claim the OAuth token endpoints
// (authorization_code, refresh_token, client_credentials, device_code, CIBA,
// token exchange) stamp on every token they hand to a client.
const OAuthIssuedClaim = "oauth_issued"

// isHostedLoginSession reports whether a validated access token may stand in
// for the user being present at this server's hosted login UI — the session
// GET /oauth/authorize, consent, device and CIBA approval act on.
//
// Holding a valid token for the user is not that. The hosted login flows mint
// their session token for the client the user is signing in to and deliver it
// only to the IdP host, but the OAuth token endpoint hands a token of the same
// shape to that client, and an API-audience token reaches every resource
// server. Either one accepted here lets its holder approve its own consent or
// mint codes for other clients — the console or identity app included — as the
// user (OAU-001). So:
//
//   - aud must be the client itself: an API-audience token belongs to a
//     resource server, never to a login session;
//   - a token the OAuth token endpoint issued is a session only when its
//     client is first-party (on this deployment's domain), which keeps the
//     identity app's own broker login and the console's cookie session working.
//
// The decision is made from the signed token alone, never from the transport:
// a non-browser caller can put any token in a Cookie header.
func isHostedLoginSession(ctx context.Context, c *JWTClaims, resolver FirstPartyClientResolver) bool {
	if c == nil || c.ClientID == "" || c.Audience != c.ClientID {
		return false
	}
	if !c.OAuthIssued {
		return true
	}
	return resolver != nil && resolver.IsFirstPartyClient(ctx, c.ClientID)
}

// RequireHostedLoginSession guards the OAuth interaction endpoints (consent,
// authorize/continue, broker resume, consent grants, device and CIBA approval).
// It must run after JWTAuthMiddleware, and refuses any token that is not the
// user's hosted login session.
func RequireHostedLoginSession(resolver FirstPartyClientResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isHostedLoginSession(r.Context(), JWTClaimsFromRequest(r), resolver) {
				resp.Error(w, http.StatusForbidden,
					"this token is not a login session at this server and cannot approve authorization requests")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
