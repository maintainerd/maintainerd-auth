package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/stretchr/testify/assert"
)

// ARC-003: the session check comes from the injected provider, not from a
// process global that skipped validation when unset. A revoked session is
// refused on the route the provider guards, with nothing set globally.
func TestUserContextMiddleware_ValidatesSessionThroughProvider(t *testing.T) {
	sessionID := uuid.New()
	var checked uuid.UUID
	provider := &mockContextProvider{
		findFn: func(_, _ string) (*authctx.UserContext, error) {
			return &authctx.UserContext{User: &authctx.AuthUser{UserID: 1, UserUUID: uuid.New()}}, nil
		},
		sessionFn: func(id uuid.UUID, _ int64) error {
			checked = id
			return apperror.NewUnauthorized("session has been revoked")
		},
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	req := WithJWTClaims(httptest.NewRequest(http.MethodGet, "/", nil),
		&JWTClaims{Sub: "user-sub", ClientID: "client-abc", SessionID: sessionID.String()})
	rr := httptest.NewRecorder()
	UserContextMiddleware(provider, newFakeCache())(next).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Equal(t, sessionID, checked)
}
