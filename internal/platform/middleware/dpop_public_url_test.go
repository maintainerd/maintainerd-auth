package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/stretchr/testify/assert"
)

// TOK-012: a proof signed by a SPA on a tenant host (which proxies /api/
// same-origin) names that host in htu; any other host gets the public URL.
func TestDPoPPublicURL(t *testing.T) {
	origPub, origID, origConsole := config.AppPublicHostname, config.AppFrontendIdentityHostname, config.AppFrontendConsoleHostname
	t.Cleanup(func() {
		config.AppPublicHostname, config.AppFrontendIdentityHostname, config.AppFrontendConsoleHostname = origPub, origID, origConsole
	})
	config.AppPublicHostname = "https://api.example.com"
	config.AppFrontendIdentityHostname = "https://identity.example.com"
	config.AppFrontendConsoleHostname = "https://console.example.com"

	req := func(host string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/token", nil)
		r.Host = host
		return r
	}
	const path = "/api/v1/oauth/token"
	assert.Equal(t, "https://acme.identity.example.com"+path, DPoPPublicURL(req("acme.identity.example.com"), path))
	assert.Equal(t, "https://identity.example.com"+path, DPoPPublicURL(req("identity.example.com"), path))
	assert.Equal(t, "https://api.example.com"+path, DPoPPublicURL(req("api.example.com"), path))
	assert.Equal(t, "https://api.example.com"+path, DPoPPublicURL(req("evil.example.net"), path))

	// TOK-012: the console reaches the data plane under /public-api/, which the
	// same-origin proxy strips and reports in X-Forwarded-Prefix.
	prefixed := func(host, prefix string) *http.Request {
		r := req(host)
		r.Header.Set("X-Forwarded-Prefix", prefix)
		return r
	}
	assert.Equal(t, "https://console.example.com/public-api"+path, DPoPPublicURL(prefixed("console.example.com", "/public-api/"), path))
	assert.Equal(t, "https://api.example.com"+path, DPoPPublicURL(prefixed("api.example.com", "/public-api"), path), "only a frontend host's proxy is trusted")
	assert.Equal(t, "https://console.example.com"+path, DPoPPublicURL(prefixed("console.example.com", "//evil.example.net"), path))
}
