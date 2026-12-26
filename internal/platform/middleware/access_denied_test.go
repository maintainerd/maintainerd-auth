package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
)

// A refused request reaches the recorder of its own router: two applications in
// one process do not take each other's denials (ARC-003).
func TestPermissionMiddleware_RecordsTheDenial(t *testing.T) {
	serve := func(record func(context.Context, AccessDenied), permissions ...string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		user := userWithPermissions(permissions...)
		req = WithAuthContext(req, &authctx.AuthContext{User: user, Tenant: &authctx.AuthTenant{TenantID: 7}})
		rr := httptest.NewRecorder()
		AccessDeniedMiddleware(record)(PermissionMiddleware([]string{"user:read"})(okHandler())).ServeHTTP(rr, req)
		return rr.Code
	}
	var first, second []AccessDenied
	recordFirst := func(_ context.Context, d AccessDenied) { first = append(first, d) }
	recordSecond := func(_ context.Context, d AccessDenied) { second = append(second, d) }

	assert.Equal(t, http.StatusForbidden, serve(recordFirst))
	assert.Equal(t, http.StatusOK, serve(recordSecond, "user:read"))
	assert.Equal(t, http.StatusForbidden, serve(nil))

	assert.Len(t, first, 1)
	assert.Equal(t, int64(7), first[0].TenantID)
	assert.Equal(t, int64(1), first[0].ActorUserID)
	assert.Equal(t, []string{"user:read"}, first[0].RequiredPermissions)
	assert.Empty(t, second)
}
