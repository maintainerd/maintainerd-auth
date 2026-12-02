package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

// PLT-003: unauthenticated SMS-OTP send carries the credential-endpoint
// 10 req/min per-IP limit, not only the 100 req/min global one.
func TestPublicSMSLogin_CredentialRateLimit(t *testing.T) {
	redisClient := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	application := &Application{RedisClient: redisClient}
	public := buildPublicRouter(initHandlers(application), application)

	var code int
	for i := 0; i < 11; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/sms-login/send?client_id=c1", strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		public.ServeHTTP(w, r)
		code = w.Code
	}
	assert.Equal(t, http.StatusTooManyRequests, code)
}

// PLT-031: public probes are never throttled by the IP limiter and tell the
// internet only up/down; the management port keeps dependency state and version.
func TestPublicProbes_NotRateLimitedAndStatusOnly(t *testing.T) {
	initServerTestJWTKeys(t)
	prev := config.AppVersion
	config.AppVersion = "9.9.9-test"
	t.Cleanup(func() { config.AppVersion = prev })

	db, mock := newGRPCHealthMockDB(t)
	mock.MatchExpectationsInOrder(false)
	redisClient := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	application := &Application{DB: db, RedisClient: redisClient}

	public := buildPublicRouter(initHandlers(application), application)
	const probes = 120 // above the public port's 100 req/min per-IP limit
	for i := 0; i < probes+1; i++ {
		mock.ExpectPing()
	}
	var last *httptest.ResponseRecorder
	for i := 0; i < probes; i++ {
		last = httptest.NewRecorder()
		public.ServeHTTP(last, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		require.Equal(t, http.StatusOK, last.Code, "probe %d", i+1)
	}
	assert.JSONEq(t, `{"status":"ready"}`, last.Body.String())

	live := httptest.NewRecorder()
	public.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/livez", nil))
	assert.NotContains(t, live.Body.String(), "9.9.9-test")

	mgmt := httptest.NewRecorder()
	buildManagementRouter(application).ServeHTTP(mgmt, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	assert.Contains(t, mgmt.Body.String(), `"dependency"`)
	assert.Contains(t, mgmt.Body.String(), "9.9.9-test")
}
