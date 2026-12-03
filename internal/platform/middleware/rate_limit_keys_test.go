package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

// PLT-011: the global tier is one budget per client across all paths, IPv6
// clients share a budget per /64, and per-route budgets key on the route
// pattern, never the raw path.
func TestIPRateLimit_KeysByClientAndRoutePattern(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	t.Cleanup(resetTrustedProxies)
	resetTrustedProxies()

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	send := func(h http.Handler, path, remote string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	t.Run("spreading over paths does not escape the global budget", func(t *testing.T) {
		mr.FlushAll()
		global := ClientRateLimitMiddleware(rdb, 3, time.Minute)(ok)
		for i := 0; i < 3; i++ {
			assert.Equal(t, http.StatusOK, send(global, fmt.Sprintf("/random-%d", i), "203.0.113.5:1"))
		}
		assert.Equal(t, http.StatusTooManyRequests, send(global, "/random-99", "203.0.113.5:1"))
	})

	t.Run("paths with a dedicated limiter skip the global budget (TOK-007)", func(t *testing.T) {
		mr.FlushAll()
		global := ClientRateLimitMiddleware(rdb, 1, time.Minute, "/api/v1/oauth/introspect")(ok)
		for i := 0; i < 5; i++ {
			assert.Equal(t, http.StatusOK, send(global, "/api/v1/oauth/introspect", "203.0.113.9:1"))
		}
		assert.Equal(t, http.StatusOK, send(global, "/other", "203.0.113.9:1"))
		assert.Equal(t, http.StatusTooManyRequests, send(global, "/other", "203.0.113.9:1"))
	})

	t.Run("one IPv6 /64 shares a budget", func(t *testing.T) {
		mr.FlushAll()
		global := ClientRateLimitMiddleware(rdb, 2, time.Minute)(ok)
		assert.Equal(t, http.StatusOK, send(global, "/a", "[2001:db8:1:2::1]:1"))
		assert.Equal(t, http.StatusOK, send(global, "/a", "[2001:db8:1:2::ffff]:1"))
		assert.Equal(t, http.StatusTooManyRequests, send(global, "/a", "[2001:db8:1:2:aaaa::9]:1"))
		assert.Equal(t, http.StatusOK, send(global, "/a", "[2001:db8:1:3::1]:1"), "another /64 has its own budget")
	})

	t.Run("per-route budget keys on the pattern", func(t *testing.T) {
		mr.FlushAll()
		r := chi.NewRouter()
		r.With(IPRateLimitMiddleware(rdb, 2, time.Minute)).Get("/tenant/{name}", ok)
		assert.Equal(t, http.StatusOK, send(r, "/tenant/a", "203.0.113.6:1"))
		assert.Equal(t, http.StatusOK, send(r, "/tenant/b", "203.0.113.6:1"))
		assert.Equal(t, http.StatusTooManyRequests, send(r, "/tenant/c", "203.0.113.6:1"))
		assert.True(t, mr.Exists("rl:ip:203.0.113.6:route:/tenant/{name}"))
	})
}
