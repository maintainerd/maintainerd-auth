package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/stretchr/testify/assert"
)

// TOK-005: a principal an earlier layer attached (MultiIssuerAuthMiddleware's
// federated user for a foreign ID token) never survives into /authorize; only
// a session this middleware validates itself does.
func TestOptionalUserContextMiddleware_DropsUpstreamPrincipal(t *testing.T) {
	initTestJWTKeys(t)
	for name, token := range map[string]string{"no token": "", "foreign token": "foreign.id.token"} {
		t.Run(name, func(t *testing.T) {
			var gotUser *authctx.AuthUser
			var gotClaims *JWTClaims
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUser = AuthFromRequest(r).User
				gotClaims = JWTClaimsFromContext(r.Context())
			})
			r := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
			if token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
			r = WithAuthContext(r, &authctx.AuthContext{User: &authctx.AuthUser{UserID: 9, UserUUID: uuid.New()}})
			r = WithJWTClaims(r, &JWTClaims{Sub: "federated"})

			mw := OptionalUserContextMiddleware(&mockContextProvider{}, newFakeCache(), &stubFirstPartyResolver{})
			mw(next).ServeHTTP(httptest.NewRecorder(), r)

			assert.Nil(t, gotUser)
			assert.Nil(t, gotClaims)
		})
	}
}
