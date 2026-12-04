package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
)

type fixedStepUpTTL int64

func (f fixedStepUpTTL) StepUpTTLSecondsByTenant(context.Context, int64) int64 { return int64(f) }

// TST-007 case 12: the tenant's step-up window, not the default, decides
// freshness. With a 60 s window, a factor proven 59 s ago passes and one proven
// 61 s ago is refused; without a tenant on the request the 300 s default holds.
func TestRequireStepUp_TenantTTLWindow(t *testing.T) {
	prev := stepUpTTLReader
	SetStepUpTTLReader(fixedStepUpTTL(60))
	t.Cleanup(func() { SetStepUpTTLReader(prev) })

	call := func(authAge time.Duration, withTenant bool) int {
		req := httptest.NewRequest(http.MethodPost, "/sensitive", nil)
		req = WithJWTClaims(req, &JWTClaims{ACR: jwt.ACRLevel2, Iat: time.Now().Unix(), AuthTime: time.Now().Add(-authAge).Unix()})
		if withTenant {
			req = WithAuthContext(req, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: 7}})
		}
		rr := httptest.NewRecorder()
		RequireStepUp(okHandler()).ServeHTTP(rr, req)
		return rr.Code
	}

	assert.Equal(t, http.StatusOK, call(59*time.Second, true), "inside the tenant window")
	assert.Equal(t, http.StatusForbidden, call(61*time.Second, true), "outside the tenant window")
	assert.Equal(t, http.StatusOK, call(61*time.Second, false), "no tenant: the default window applies")
	assert.Equal(t, http.StatusForbidden, call(time.Duration(DefaultStepUpTTLSeconds+1)*time.Second, false), "past the default window")
}
