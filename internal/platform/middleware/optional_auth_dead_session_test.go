package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-005: a hosted-login token whose session was revoked, or whose account was
// disabled, must not count as a session on /oauth/authorize, or it would mint a
// fresh code and refresh family from a dead login.
func TestOptionalUserContextMiddleware_DeadSessionOrInactiveUser(t *testing.T) {
	initTestJWTKeys(t)
	userUUID := uuid.New()
	tok, err := jwt.GenerateAccessTokenWithOptions(
		userUUID.String(), "openid", "https://auth.example.com",
		"my-client", "my-client", "provider-1",
		&jwt.AccessTokenOptions{SessionID: uuid.NewString()},
	)
	require.NoError(t, err)

	run := func(t *testing.T, status string, sessionErr error) *authctx.AuthUser {
		t.Helper()
		prev := defaultSessionValidator
		defaultSessionValidator = &mockSessionValidator{validateAndTouchFn: func(uuid.UUID, int64) error { return sessionErr }}
		t.Cleanup(func() { defaultSessionValidator = prev })

		var captured *authctx.AuthUser
		next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { captured = AuthFromRequest(r).User })
		provider := &mockContextProvider{findFn: func(_, _ string) (*authctx.UserContext, error) {
			return &authctx.UserContext{User: &authctx.AuthUser{UserID: 1, UserUUID: userUUID, Status: status}}, nil
		}}
		mw := OptionalUserContextMiddleware(provider, newFakeCache(), &stubFirstPartyResolver{})
		req := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rr := httptest.NewRecorder()
		mw(next).ServeHTTP(rr, req)
		assert.Equal(t, http.StatusOK, rr.Code)
		return captured
	}

	assert.NotNil(t, run(t, "active", nil), "a live session of an active user is a session")
	assert.Nil(t, run(t, "active", apperror.NewUnauthorized("session has been revoked")), "revoked session")
	assert.Nil(t, run(t, "suspended", nil), "suspended account")
}
