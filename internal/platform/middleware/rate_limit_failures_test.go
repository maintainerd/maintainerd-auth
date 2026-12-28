package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFailedAttemptRateLimit(t *testing.T) {
	send := func(h http.Handler, ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login", nil)
		r.RemoteAddr = ip + ":4000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	t.Run("an office signing in at once is not held back", func(t *testing.T) {
		h := FailedAttemptRateLimitMiddleware(newTestRedisClient(t), 5, time.Minute)(statusHandler(http.StatusOK))
		for range 100 {
			assert.Equal(t, http.StatusOK, send(h, "10.2.0.1").Code)
		}
	})

	t.Run("wrong passwords are, per address, and say how long to wait", func(t *testing.T) {
		h := FailedAttemptRateLimitMiddleware(newTestRedisClient(t), 5, time.Minute)(statusHandler(http.StatusUnauthorized))
		for range 5 {
			assert.Equal(t, http.StatusUnauthorized, send(h, "10.2.0.2").Code)
		}
		refused := send(h, "10.2.0.2")
		assert.Equal(t, http.StatusTooManyRequests, refused.Code)
		assert.NotEmpty(t, refused.Header().Get("Retry-After"))
		assert.Equal(t, http.StatusUnauthorized, send(h, "10.2.0.3").Code)
	})

	t.Run("a burst sent at once does not slip past", func(t *testing.T) {
		var handled atomic.Int32
		release := make(chan struct{})
		h := FailedAttemptRateLimitMiddleware(newTestRedisClient(t), 5, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			handled.Add(1)
			<-release
			w.WriteHeader(http.StatusUnauthorized)
		}))
		var wg sync.WaitGroup
		var refused atomic.Int32
		for range 40 {
			wg.Go(func() {
				if send(h, "10.2.0.4").Code == http.StatusTooManyRequests {
					refused.Add(1)
				}
			})
		}
		assert.Eventually(t, func() bool { return refused.Load() == 35 }, 5*time.Second, 5*time.Millisecond)
		close(release)
		wg.Wait()
		assert.EqualValues(t, 5, handled.Load())
	})

	t.Run("a server fault and a visit without a credential do not count", func(t *testing.T) {
		fault := FailedAttemptRateLimitMiddleware(newTestRedisClient(t), 2, time.Minute)(statusHandler(http.StatusBadGateway))
		visit := FailedAttemptRateLimitMiddleware(newTestRedisClient(t), 2, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			NothingAttempted(r.Context())
			w.WriteHeader(http.StatusUnauthorized)
		}))
		for range 10 {
			assert.Equal(t, http.StatusBadGateway, send(fault, "10.2.0.5").Code)
			assert.Equal(t, http.StatusUnauthorized, send(visit, "10.2.0.5").Code)
		}
	})
}
