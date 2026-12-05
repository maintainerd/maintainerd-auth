package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
)

// TST-027 case 1: step-up freshness is measured on the injected clock, to the
// second: auth_time + ttl is still fresh, one second later it is not.
func TestRequireStepUpAt_FreshnessBoundary(t *testing.T) {
	authTime := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	limit := authTime.Add(DefaultStepUpTTLSeconds * time.Second)
	fake := clock.NewFake(authTime)
	mw := RequireStepUpAt(fake)

	for _, tc := range []struct {
		name string
		at   time.Time
		want int
	}{
		{"T-1s", limit.Add(-time.Second), http.StatusOK},
		{"T", limit, http.StatusOK},
		{"T+1s", limit.Add(time.Second), http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake.Set(tc.at)
			req := WithJWTClaims(httptest.NewRequest(http.MethodPost, "/sensitive", nil), &JWTClaims{ACR: jwt.ACRLevel2, AuthTime: authTime.Unix()})
			rr := httptest.NewRecorder()
			mw(okHandler()).ServeHTTP(rr, req)
			assert.Equal(t, tc.want, rr.Code)
		})
	}
}
