package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pdpRequest(claims *JWTClaims) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/authorize", nil)
	if claims == nil {
		return r
	}
	return WithJWTClaims(r, claims)
}

func serveStatus(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// IAM-030: the REST decision point was unthrottled. A principal gets exactly
// its limit, then 429 with a Retry-After inside the window; a service of the
// same name in another tenant keeps its own budget.
func TestPDPRateLimitMiddleware_LimitAndNeighbours(t *testing.T) {
	rdb := newTestRedisClient(t)
	h := PDPRateLimitMiddleware(rdb, 2, 0)(okHandler())
	core := &JWTClaims{Service: "core", ClientID: "core-client", TenantID: 1}

	assert.Equal(t, http.StatusOK, serveStatus(h, pdpRequest(core)).Code)
	assert.Equal(t, http.StatusOK, serveStatus(h, pdpRequest(core)).Code, "the call AT the limit is served")
	over := serveStatus(h, pdpRequest(core))
	assert.Equal(t, http.StatusTooManyRequests, over.Code, "the call over the limit is refused")
	retry, err := strconv.Atoi(over.Header().Get("Retry-After"))
	require.NoError(t, err)
	assert.True(t, retry >= 1 && retry <= 60, "Retry-After %d is the rest of the one-minute window", retry)

	otherTenant := &JWTClaims{Service: "core", ClientID: "core-client", TenantID: 2}
	assert.Equal(t, http.StatusOK, serveStatus(h, pdpRequest(otherTenant)).Code, "another tenant's core is not throttled by this one")
	otherService := &JWTClaims{Service: "storage", ClientID: "storage-client", TenantID: 1}
	assert.Equal(t, http.StatusOK, serveStatus(h, pdpRequest(otherService)).Code)
}

// With no PDP limit of its own the REST decision point charges the gRPC key,
// so a caller cannot double its budget by switching transport; with one, it
// charges its own key.
func TestPDPRateLimitMiddleware_KeyFollowsBudget(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	core := &JWTClaims{Service: "core", TenantID: 7}

	serveStatus(PDPRateLimitMiddleware(rdb, 5, 0)(okHandler()), pdpRequest(core))
	got, err := mr.Get(GRPCRateKeyPrefix + "7:svc:core")
	require.NoError(t, err)
	assert.Equal(t, "1", got)

	serveStatus(PDPRateLimitMiddleware(rdb, 5, 50)(okHandler()), pdpRequest(core))
	got, err = mr.Get(PDPRateKeyPrefix + "7:svc:core")
	require.NoError(t, err)
	assert.Equal(t, "1", got)
}

func TestPDPRateLimitMiddleware_PassThrough(t *testing.T) {
	core := &JWTClaims{Service: "core", TenantID: 1}
	t.Run("no Redis", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, serveStatus(PDPRateLimitMiddleware(nil, 1, 0)(okHandler()), pdpRequest(core)).Code)
	})
	t.Run("no claims: the JWT middleware has already refused it", func(t *testing.T) {
		h := PDPRateLimitMiddleware(newTestRedisClient(t), 1, 0)(okHandler())
		for range 3 {
			assert.Equal(t, http.StatusOK, serveStatus(h, pdpRequest(nil)).Code)
		}
	})
	t.Run("Redis down fails open", func(t *testing.T) {
		mr := miniredis.RunT(t)
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
		mr.Close()
		h := PDPRateLimitMiddleware(rdb, 1, 0)(okHandler())
		for range 3 {
			assert.Equal(t, http.StatusOK, serveStatus(h, pdpRequest(core)).Code)
		}
	})
}

func TestPrincipalRateKey(t *testing.T) {
	assert.Equal(t, "3:svc:core", PrincipalRateKey(&JWTClaims{Service: "core", ClientID: "c", Sub: "s", TenantID: 3}))
	assert.Equal(t, "3:client:c", PrincipalRateKey(&JWTClaims{ClientID: "c", Sub: "s", TenantID: 3}))
	assert.Equal(t, "3:sub:s", PrincipalRateKey(&JWTClaims{Sub: "s", TenantID: 3}))
}

func TestPDPRateBudget(t *testing.T) {
	prefix, limit := PDPRateBudget(600, 0)
	assert.Equal(t, GRPCRateKeyPrefix, prefix)
	assert.Equal(t, 600, limit)
	prefix, limit = PDPRateBudget(600, 6000)
	assert.Equal(t, PDPRateKeyPrefix, prefix)
	assert.Equal(t, 6000, limit)
}

func TestPrincipalRateLimitHitAndSpent(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})

	spent, ok := PrincipalRateLimitSpent(ctx, rdb, "k", 1)
	assert.True(t, ok)
	assert.False(t, spent, "an unseen key has budget left")

	allowed, _, ok := PrincipalRateLimitHit(ctx, rdb, "k", 1, time.Minute)
	assert.True(t, ok)
	assert.True(t, allowed)
	spent, _ = PrincipalRateLimitSpent(ctx, rdb, "k", 1)
	assert.True(t, spent)

	// A key that somehow lost its TTL still answers with a bounded backoff.
	require.NoError(t, mr.Set("no-ttl", "5"))
	allowed, retryAfter, ok := PrincipalRateLimitHit(ctx, rdb, "no-ttl", 1, time.Minute)
	assert.True(t, ok)
	assert.False(t, allowed)
	assert.Equal(t, time.Minute, retryAfter)

	mr.Close()
	allowed, _, ok = PrincipalRateLimitHit(ctx, rdb, "k", 1, time.Minute)
	assert.False(t, ok, "the caller learns Redis did not answer")
	assert.True(t, allowed)
	_, ok = PrincipalRateLimitSpent(ctx, rdb, "k", 1)
	assert.False(t, ok)
}
