package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
)

type tenantSpyService struct{ got []int64 }

func (s *tenantSpyService) GetSummary(_ context.Context, tenantID int64) (*SummaryResponseDTO, error) {
	s.got = append(s.got, tenantID)
	return &SummaryResponseDTO{}, nil
}

// TestHandler_GetSummary_CountsTheCallersTenant (TST-013 cases 7 and 12): the
// summary is counted for the auth-context tenant; a tenant_id in the query
// string is ignored.
func TestHandler_GetSummary_CountsTheCallersTenant(t *testing.T) {
	const callerTenant int64 = 7331
	svc := &tenantSpyService{}
	r := httptest.NewRequest(http.MethodGet, "/dashboard/summary?tenant_id=99", nil)
	r = middleware.WithAuthContext(r, &authctx.AuthContext{
		User:   &authctx.AuthUser{UserID: 5, UserUUID: uuid.New()},
		Tenant: &authctx.AuthTenant{TenantID: callerTenant, TenantUUID: uuid.New()},
	})
	w := httptest.NewRecorder()
	NewHandler(svc).GetSummary(w, r)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []int64{callerTenant}, svc.got)
}
