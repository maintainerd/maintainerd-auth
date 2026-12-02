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
}
