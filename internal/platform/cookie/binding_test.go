package cookie

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBindingCookies(t *testing.T) {
	tests := []struct {
		name       string
		cookieName string
		maxAge     int
		set        func(http.ResponseWriter, string)
		read       func(*http.Request) string
	}{
		{"authorize binding", "__Host-authz_binding", authorizeBindingMaxAge, SetAuthorizeBindingCookie, AuthorizeBindingValue},
		{"broker binding", "__Host-broker_binding", brokerBindingMaxAge, SetBrokerBindingCookie, BrokerBindingValue},
	}
	for _, tc := range tests {
		t.Run(tc.name+" set is host-only, Secure and httpOnly", func(t *testing.T) {
			oldSecure, oldDomain := config.CookieSecure, config.CookieDomain
			t.Cleanup(func() { config.CookieSecure, config.CookieDomain = oldSecure, oldDomain })
			config.CookieSecure = false
			config.CookieDomain = "example.com"

			rr := httptest.NewRecorder()
			tc.set(rr, "raw-secret")

			c := findCookie(t, rr, tc.cookieName)
			require.NotNil(t, c)
			assert.Equal(t, "raw-secret", c.Value)
			assert.Equal(t, tc.maxAge, c.MaxAge)
			assert.Equal(t, "/", c.Path)
			assert.Empty(t, c.Domain, "__Host- cookies must not carry a Domain")
			assert.True(t, c.Secure, "__Host- prefix forces Secure even with COOKIE_SECURE=false")
			assert.True(t, c.HttpOnly)
		})
		t.Run(tc.name+" read present", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{Name: tc.cookieName, Value: "from-cookie"})
			assert.Equal(t, "from-cookie", tc.read(req))
		})
		t.Run(tc.name+" read absent returns empty", func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{Name: "authz_binding", Value: "unprefixed-plant"})
			assert.Equal(t, "", tc.read(req))
		})
	}

	t.Run("clear authorize binding deletes the cookie", func(t *testing.T) {
		rr := httptest.NewRecorder()
		ClearAuthorizeBindingCookie(rr)

		c := findCookie(t, rr, "__Host-authz_binding")
		require.NotNil(t, c)
		assert.Equal(t, "", c.Value)
		assert.Equal(t, -1, c.MaxAge)
	})
}

// authPolicyResponse carries the per-client cookie policy fields SetAuthCookies
// reads by reflection.
type authPolicyResponse struct {
	AccessToken        string
	RefreshToken       string
	ExpiresIn          int64
	CookieSecure       *bool
	CookieHTTPOnly     *bool
	CookieSameSite     string
	RefreshTokenMaxAge int
}

func TestSetAuthCookies_PerClientCookiePolicy(t *testing.T) {
	oldSecure, oldSameSite, oldDomain := config.CookieSecure, config.CookieSameSite, config.CookieDomain
	t.Cleanup(func() {
		config.CookieSecure, config.CookieSameSite, config.CookieDomain = oldSecure, oldSameSite, oldDomain
	})
	config.CookieSecure = true
	config.CookieSameSite = "lax"
	config.CookieDomain = ""

	f := false

	t.Run("policy overrides httpOnly, SameSite and refresh max-age", func(t *testing.T) {
		rr := httptest.NewRecorder()
		SetAuthCookies(rr, authPolicyResponse{
			AccessToken:        "at",
			RefreshToken:       "rt",
			ExpiresIn:          600,
			CookieHTTPOnly:     &f,
			CookieSameSite:     "strict",
			RefreshTokenMaxAge: 3600,
		})

		at := findCookie(t, rr, "__Host-access_token")
		require.NotNil(t, at)
		assert.False(t, at.HttpOnly, "per-client CookieHTTPOnly=false is honoured")
		assert.Equal(t, http.SameSiteStrictMode, at.SameSite, "explicit strict overrides global lax")
		assert.Equal(t, 600, at.MaxAge)

		rt := findCookie(t, rr, "__Secure-refresh_token")
		require.NotNil(t, rt)
		assert.Equal(t, 3600, rt.MaxAge, "RefreshTokenMaxAge overrides the 7-day default")
	})

	t.Run("CookieSecure=false cannot downgrade a prefixed cookie", func(t *testing.T) {
		rr := httptest.NewRecorder()
		SetAuthCookies(rr, &authPolicyResponse{AccessToken: "at", CookieSecure: &f, CookieSameSite: "none"})

		at := findCookie(t, rr, "__Host-access_token")
		require.NotNil(t, at)
		assert.True(t, at.Secure, "__Host- prefix keeps Secure regardless of client policy")
		assert.Equal(t, http.SameSiteNoneMode, at.SameSite, "None stays None on a Secure cookie")
	})

	t.Run("no policy keeps httpOnly and the default refresh max-age", func(t *testing.T) {
		rr := httptest.NewRecorder()
		SetAuthCookies(rr, authPolicyResponse{AccessToken: "at", RefreshToken: "rt", ExpiresIn: 600})

		at := findCookie(t, rr, "__Host-access_token")
		require.NotNil(t, at)
		assert.True(t, at.HttpOnly)
		assert.Equal(t, http.SameSiteLaxMode, at.SameSite, "falls back to COOKIE_SAMESITE")

		rt := findCookie(t, rr, "__Secure-refresh_token")
		require.NotNil(t, rt)
		assert.Equal(t, 7*24*60*60, rt.MaxAge)
	})
}

func TestSameSiteString(t *testing.T) {
	old := config.CookieSameSite
	t.Cleanup(func() { config.CookieSameSite = old })
	config.CookieSameSite = "none"

	tests := []struct {
		in   string
		want http.SameSite
	}{
		{"lax", http.SameSiteLaxMode},
		{" LAX ", http.SameSiteLaxMode},
		{"none", http.SameSiteNoneMode},
		{"Strict", http.SameSiteStrictMode},
		{"", http.SameSiteNoneMode},
		{"bogus", http.SameSiteNoneMode},
	}
	for _, tc := range tests {
		t.Run("value "+tc.in, func(t *testing.T) {
			assert.Equal(t, tc.want, sameSiteString(tc.in))
		})
	}
}
