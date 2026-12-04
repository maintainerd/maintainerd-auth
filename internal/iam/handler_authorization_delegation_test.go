package iam

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-019: a delegated (RFC 8693 act) token's PDP answer is the actor
// service's policy decision bounded by the delegating user's permissions.
func TestAuthorizationGRPCHandler_Authorize_DelegatedTokenBoundedByUser(t *testing.T) {
	h := NewAuthorizationGRPCHandler(&mockAuthorizationService{
		authorizeFn: func(req AuthzRequest) Decision {
			assert.Equal(t, "core", req.Principal)
			return Decision{Allowed: true, Reason: "matched allow"}
		},
	})
	delegated := func(perms ...string) context.Context {
		ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{
			Service: "core", TenantID: 77, Actor: "core-client",
		})
		role := authctx.AuthRole{}
		for _, p := range perms {
			role.Permissions = append(role.Permissions, authctx.AuthPermission{Name: p})
		}
		return middleware.WithAuthContextValue(ctx, &authctx.AuthContext{User: &authctx.AuthUser{Roles: []authctx.AuthRole{role}}})
	}

	res, err := h.Authorize(delegated("user:read"), &authv1.AuthorizeRequest{Action: "tenant:delete", Resource: "*"})
	require.NoError(t, err)
	assert.False(t, res.Allowed, "the user does not hold tenant:delete")

	res, err = h.Authorize(delegated("tenant:delete"), &authv1.AuthorizeRequest{Action: "tenant:delete", Resource: "*"})
	require.NoError(t, err)
	assert.True(t, res.Allowed)

	// No resolved user on a delegated token: deny, never the service's own answer.
	noUser := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{Service: "core", TenantID: 77, Actor: "core-client"})
	res, err = h.Authorize(noUser, &authv1.AuthorizeRequest{Action: "tenant:delete", Resource: "*"})
	require.NoError(t, err)
	assert.False(t, res.Allowed)
}

// The REST PDP and both bundle routes cannot resolve the delegating user, so a
// delegated token is refused there rather than answered as the bare service.
func TestAuthorization_DelegatedTokenRefusedWhereUserIsNotResolved(t *testing.T) {
	h := NewAuthorizationHandler(&mockAuthorizationService{
		authorizeFn: func(AuthzRequest) Decision {
			t.Fatal("a delegated token must not reach the REST decision")
			return Decision{}
		},
	})
	claims := &middleware.JWTClaims{Service: "core", TenantID: 77, Actor: "core-client"}

	w := httptest.NewRecorder()
	h.Authorize(w, middleware.WithJWTClaims(httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(`{"action":"tenant:delete","resource":"*"}`)), claims))
	assert.Equal(t, http.StatusForbidden, w.Code)

	w = httptest.NewRecorder()
	h.PolicyBundle(w, middleware.WithJWTClaims(httptest.NewRequest(http.MethodGet, "/services/me/policy-bundle", nil), claims))
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	_, ok := serviceIdentityFromContext(middleware.ContextWithJWTClaims(context.Background(), claims))
	assert.False(t, ok)
}
