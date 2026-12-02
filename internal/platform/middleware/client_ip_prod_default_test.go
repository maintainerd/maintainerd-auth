package middleware

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// PLT-005: with TRUSTED_PROXY_CIDRS unset, production trusts only loopback, so
// a pod or VPN client on private address space cannot set its own client IP
// with X-Forwarded-For. Development keeps the docker-compose private ranges.
func TestExtractClientIP_ProductionDefaultTrustsLoopbackOnly(t *testing.T) {
	origEnv := config.AppEnv
	t.Cleanup(func() { config.AppEnv = origEnv; resetTrustedProxies() })
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	t.Setenv("TRUST_ALL_PROXIES", "")
	req := func() *http.Request {
		r, _ := http.NewRequest(http.MethodPost, "/login", nil)
		r.RemoteAddr = "10.8.0.5:5555"
		r.Header.Set("X-Forwarded-For", "198.51.100.7")
		return r
	}

	config.AppEnv = "production"
	resetTrustedProxies()
	assert.Equal(t, "10.8.0.5", extractClientIP(req()), "a private peer is not a trusted proxy in production")

	config.AppEnv = "development"
	resetTrustedProxies()
	assert.Equal(t, "198.51.100.7", extractClientIP(req()), "development keeps the compose network trusted")
}
