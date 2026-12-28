package middleware

import (
	"context"
	"net/http"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
)

// DeletedClientResolver reports whether no client has this identifier any
// more. A lookup that failed is not a deleted client.
type DeletedClientResolver interface {
	IsDeletedClient(ctx context.Context, clientIdentifier string) bool
}

// withoutDeletedClientToken turns a request whose token belongs to a client
// that is gone, usually with its whole tenant, into one without a credential.
// The caller is then signed out like after any other ended session: protected
// routes answer 401, and the public ones still work for a browser that keeps
// the old cookie (MTN-025). nil: the client exists, or it could not be asked.
func withoutDeletedClientToken(r *http.Request, resolver any, clientID string) *http.Request {
	clients, ok := resolver.(DeletedClientResolver)
	if !ok || clientID == "" || !clients.IsDeletedClient(r.Context(), clientID) {
		return nil
	}
	r = r.Clone(ContextWithJWTClaims(r.Context(), nil))
	r.Header.Del("Authorization")
	cookie.DropAccessToken(r)
	return WithAuthContext(r, &authctx.AuthContext{})
}
