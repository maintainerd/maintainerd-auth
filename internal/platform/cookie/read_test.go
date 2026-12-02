package cookie

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
)

// TOK-014: only the cookie this deployment issues is read. A sibling subdomain
// can plant an unprefixed (or __Secure-) cookie; it must never win.
func TestAuthTokenFromRequest_ReadsOnlyTheIssuedName(t *testing.T) {
	orig := config.CookieDomain
	t.Cleanup(func() { config.CookieDomain = orig })

	req := func(cookies ...*http.Cookie) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		return r
	}

	config.CookieDomain = ""
	assert.Equal(t, "victim", AccessTokenFromRequest(req(
		&http.Cookie{Name: "access_token", Value: "attacker"},
		&http.Cookie{Name: "__Host-access_token", Value: "victim"},
	)))
	assert.Empty(t, AccessTokenFromRequest(req(&http.Cookie{Name: "access_token", Value: "attacker"})))
	assert.Empty(t, AccessTokenFromRequest(req(&http.Cookie{Name: "__Secure-access_token", Value: "attacker"})),
		"a host-only deployment never issues __Secure-, which a sibling can plant")

	config.CookieDomain = "example.com"
	assert.Equal(t, "shared", AccessTokenFromRequest(req(&http.Cookie{Name: "__Secure-access_token", Value: "shared"})))

	assert.Equal(t, "victim-rt", RefreshTokenFromRequest(req(
		&http.Cookie{Name: "refresh_token", Value: "attacker-rt"},
		&http.Cookie{Name: "__Secure-refresh_token", Value: "victim-rt"},
	)))
	assert.Empty(t, RefreshTokenFromRequest(req(&http.Cookie{Name: "refresh_token", Value: "attacker-rt"})))
}
