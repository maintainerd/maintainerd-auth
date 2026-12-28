package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// goneResolver knows two clients, "app" and nothing else; neither is allowed in.
type goneResolver struct{}

func (goneResolver) IsManagementClient(context.Context, string) bool { return false }
func (goneResolver) IsFirstPartyClient(context.Context, string) bool { return false }
func (goneResolver) IsDeletedClient(_ context.Context, id string) bool {
	return id != "app"
}

// After a tenant is deleted its people still hold a valid token of a client that
// is gone. They are signed out, not told about scopes, and public reads work
// (MTN-025).
func TestGates_TokenOfADeletedClientIsNoToken(t *testing.T) {
	initTestJWTKeys(t)
	mint := func(clientID string) string {
		tok, err := jwt.GenerateAccessToken(uuid.NewString(), "read", "https://auth.example.com", clientID, clientID, "provider-1")
		require.NoError(t, err)
		return tok
	}
	for name, gate := range map[string]func(http.Handler) http.Handler{
		"management":  RequireManagementClient(goneResolver{}),
		"first party": RequireFirstPartyClient(goneResolver{}),
	} {
		for source, attach := range map[string]func(*http.Request, string){
			"header": func(r *http.Request, tok string) { r.Header.Set("Authorization", "Bearer "+tok) },
			"session cookie": func(r *http.Request, tok string) {
				r.AddCookie(&http.Cookie{Name: "__Host-access_token", Value: tok})
				r.AddCookie(&http.Cookie{Name: "other", Value: "kept"})
			},
		} {
			t.Run(name+" "+source, func(t *testing.T) {
				var reached *http.Request
				serve := func(clientID string) int {
					reached = nil
					r := httptest.NewRequest(http.MethodGet, "/", nil)
					attach(r, mint(clientID))
					w := httptest.NewRecorder()
					gate(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { reached = r })).ServeHTTP(w, r)
					return w.Code
				}

				assert.Equal(t, http.StatusOK, serve("gone"))
				require.NotNil(t, reached)
				token, _ := bearerOrCookieTokenWithScheme(reached)
				assert.Empty(t, token, "nothing behind the gate can use the token")
				assert.Nil(t, JWTClaimsFromRequest(reached))
				if source == "session cookie" {
					_, err := reached.Cookie("other")
					assert.NoError(t, err)
				}

				assert.Equal(t, http.StatusForbidden, serve("app"), "a client that exists is refused as before")
				assert.Nil(t, reached)
			})
		}
	}
}
