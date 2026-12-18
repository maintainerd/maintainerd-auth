package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// PrincipalRateWindow is the fixed window of the per-principal budgets on the
// gRPC surface and the REST PDP (IAM-030).
const PrincipalRateWindow = time.Minute

// PDPRateKeyPrefix keys the decision-point budget (Authorize, the policy bundle
// and introspection) when it has its own limit; GRPCRateKeyPrefix keys every
// other gRPC call, and the decision point too when it has no limit of its own.
const (
	PDPRateKeyPrefix  = "rl:pdp:principal:"
	GRPCRateKeyPrefix = "rl:grpc:principal:"
)

// PrincipalRateKey names one machine principal's budget: the tenant, then the
// service, else the client, else the subject. The tenant is part of it because
// service names are unique per tenant only, so two tenants' "core" services
// must not spend one budget.
func PrincipalRateKey(claims *JWTClaims) string {
	id := "sub:" + claims.Sub
	switch {
	case claims.Service != "":
		id = "svc:" + claims.Service
	case claims.ClientID != "":
		id = "client:" + claims.ClientID
	}
	return strconv.FormatInt(claims.TenantID, 10) + ":" + id
}

// PDPRateBudget is the key prefix and limit the decision point charges: its
// own budget when pdpLimit > 0, otherwise the principal's general gRPC budget,
// so REST and gRPC decisions share one ceiling.
func PDPRateBudget(generalLimit, pdpLimit int) (string, int) {
	if pdpLimit > 0 {
		return PDPRateKeyPrefix, pdpLimit
	}
	return GRPCRateKeyPrefix, generalLimit
}

// PrincipalRateLimitHit charges one call to key in Redis, the budget every
// replica shares. ok is false when Redis could not answer; the caller then
// decides how to degrade. retryAfter is the time left in the window.
func PrincipalRateLimitHit(ctx context.Context, rdb *redis.Client, key string, limit int, window time.Duration) (allowed bool, retryAfter time.Duration, ok bool) {
	count, ok := recordRateLimitHit(ctx, rdb, key, window)
	if !ok {
		return true, 0, false
	}
	if count <= limit {
		return true, 0, true
	}
	if ttl, err := rdb.PTTL(ctx, key).Result(); err == nil && ttl > 0 {
		return false, ttl, true
	}
	return false, window, true
}

// PrincipalRateLimitSpent reports, without charging, whether key has used its
// budget. ok is false when Redis could not answer.
func PrincipalRateLimitSpent(ctx context.Context, rdb *redis.Client, key string, limit int) (spent bool, ok bool) {
	count, err := rdb.Get(ctx, key).Int()
	if errors.Is(err, redis.Nil) {
		return false, true
	}
	if err != nil {
		return false, false
	}
	return count >= limit, true
}

// PDPRateLimitMiddleware is the per-principal budget of the REST decision point
// (POST /authorize, GET /services/me/policy-bundle), the twin of the gRPC one:
// same key, same limit, so a caller cannot double its budget by switching
// transport (IAM-030). It runs after JWTAuthMiddleware. A nil rdb or limit <= 0
// disables it; a Redis error fails open, as the management limiters do.
func PDPRateLimitMiddleware(rdb *redis.Client, generalLimit, pdpLimit int) Middleware {
	prefix, limit := PDPRateBudget(generalLimit, pdpLimit)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := JWTClaimsFromRequest(r)
			if rdb == nil || limit <= 0 || claims == nil {
				next.ServeHTTP(w, r)
				return
			}
			key := prefix + PrincipalRateKey(claims)
			if allowed, retryAfter, _ := PrincipalRateLimitHit(r.Context(), rdb, key, limit, PrincipalRateWindow); !allowed {
				writeTenantRateLimited(w, r, extractClientIP(r), "pdp_principal_rate_limited", fmt.Sprintf(
					"principal %s exceeded %d decision requests/min", PrincipalRateKey(claims), limit), retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
