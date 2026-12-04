package auditlog

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// TestManagementAuditLogHandler_List_IgnoresAQueryTenant (TST-013 case 12): a
// tenant_id or tenant_uuid in the query string of another tenant does not
// widen or move the listing; the repository is queried for the auth-context
// tenant only.
func TestManagementAuditLogHandler_List_IgnoresAQueryTenant(t *testing.T) {
	var got []int64
	repo := &mockManagementAuditLogRepo{
		findPaginatedFn: func(tenantID int64, _ ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error) {
			got = append(got, tenantID)
			return nil, 0, nil
		},
	}
	rec := httptest.NewRecorder()
	NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).List(rec,
		managementAuditLogRequest(http.MethodGet, "/management-audit-log?tenant_id=99&actor_tenant_id=99&tenant_uuid="+uuid.NewString()))
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []int64{42}, got)
}
