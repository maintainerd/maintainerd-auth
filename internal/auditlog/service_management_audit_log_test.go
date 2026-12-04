package auditlog

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type recordingRepo struct {
	ManagementAuditLogRepository
	rows []ManagementAuditLog
}

func (r *recordingRepo) Create(_ context.Context, rec *ManagementAuditLog) error {
	r.rows = append(r.rows, *rec)
	return nil
}

// MTN-013: root IT acting on another tenant is logged in that tenant, naming
// the actor's tenant, and twinned in the actor's (root) tenant. A same-tenant
// action is one row with no actor tenant.
func TestManagementAuditLogger_CrossTenantTwin(t *testing.T) {
	actor := int64(5)
	t.Run("cross-tenant writes the target row and the root twin", func(t *testing.T) {
		repo := &recordingRepo{}
		ctx := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 7, ActorTenant: 1, CrossTenant: true})
		require.NoError(t, NewManagementAuditLogger(repo).Log(ctx, LogEntry{TenantID: 7, ActorUserID: &actor, Action: "tenant.update"}))
		require.Len(t, repo.rows, 2)
		assert.Equal(t, int64(7), *repo.rows[0].TenantID)
		assert.Equal(t, int64(1), *repo.rows[0].ActorTenantID)
		assert.Equal(t, int64(1), *repo.rows[1].TenantID)
		assert.Equal(t, int64(1), *repo.rows[1].ActorTenantID)
		assert.Equal(t, "tenant.update", repo.rows[1].Action)
	})
	t.Run("an explicit actor tenant wins over the scope", func(t *testing.T) {
		repo := &recordingRepo{}
		require.NoError(t, NewManagementAuditLogger(repo).Log(context.Background(), LogEntry{TenantID: 7, ActorTenantID: 1, Action: "update"}))
		require.Len(t, repo.rows, 2)
	})
	t.Run("same tenant writes one row", func(t *testing.T) {
		repo := &recordingRepo{}
		ctx := tenancy.With(context.Background(), &tenancy.Scope{TenantID: 7, ActorTenant: 7})
		require.NoError(t, NewManagementAuditLogger(repo).Log(ctx, LogEntry{TenantID: 7, Action: "role.create"}))
		require.Len(t, repo.rows, 1)
		assert.Nil(t, repo.rows[0].ActorTenantID)
	})
}

type captureLogger struct {
	got []LogEntry
	err error
}

func (c *captureLogger) Log(_ context.Context, e LogEntry) error {
	c.got = append(c.got, e)
	return c.err
}

// ARC-002: every handler records through Record.
func TestRecord(t *testing.T) {
	r := httptest.NewRequest("POST", "/x", nil)
	actor := int64(5)
	id := uuid.New()

	t.Run("passes every field to the logger", func(t *testing.T) {
		l := &captureLogger{}
		Record(r, l, 3, &actor, "role.create", "role", "r1", &id, `{"a":1}`, "success")
		assert.Equal(t, []LogEntry{{
			TenantID: 3, ActorUserID: &actor, Action: "role.create", ResourceType: "role",
			ResourceID: "r1", ResourceUUID: &id, Changes: `{"a":1}`, Outcome: "success",
		}}, l.got)
	})
	t.Run("a nil logger records nothing", func(t *testing.T) {
		assert.NotPanics(t, func() { Record(r, nil, 3, nil, "a", "b", "c", nil, "", "") })
	})
	t.Run("a failed write does not panic", func(t *testing.T) {
		l := &captureLogger{err: errors.New("db")}
		Record(r, l, 3, nil, "a", "b", "c", nil, "", "")
		assert.Len(t, l.got, 1)
	})
}
