package tenant

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// rootITOn is the context the cross-tenant rule returns when it grants root IT
// a call on tenantID (middleware.AuthorizeCrossTenant).
func rootITOn(tenantID int64) context.Context {
	return tenancy.With(context.Background(), &tenancy.Scope{TenantID: tenantID, ActorTenant: 999, CrossTenant: true})
}

func newMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return gormDB, mock
}

// mockUserRepo satisfies the tenant.UserReader consumer interface.
type mockUserRepo struct {
	findByUUIDFn func(uuid.UUID) (*MemberUser, error)
	findByIDFn   func(int64) (*MemberUser, error)
}

func (m *mockUserRepo) FindByUUID(_ context.Context, id uuid.UUID) (*MemberUser, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(id)
	}
	return nil, nil
}

func (m *mockUserRepo) FindByID(_ context.Context, id int64) (*MemberUser, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, nil
}

// validPagination returns a valid pagination request for filter-validation tests.
func validPagination() PaginationRequestDTO {
	return PaginationRequestDTO{Page: 1, Limit: 10}
}

// testCascadeModels returns a 30-element cascade model list (matching the
// production cascade length) so DeleteByUUID issues the expected number of
// cascade DELETEs in tests.
func testCascadeModels() []any {
	m := make([]any, 30)
	for i := range m {
		m[i] = &Tenant{}
	}
	return m
}

// stubActor is a test AccessActor backed by a fixed identity list. Shared by the
// tenant-access tests in service_tenant_test.go and the isolation tests.
type stubActor struct{ identities []AccessIdentity }

func (s stubActor) AccessIdentities() []AccessIdentity { return s.identities }

// buildUserWithIdentities creates an AccessActor with the provided identities.
func buildUserWithIdentities(identities []AccessIdentity) AccessActor {
	return stubActor{identities: identities}
}

// buildTenant creates a minimal tenant for access/isolation tests.
func buildTenant(id int64, isSystem bool) *Tenant {
	return &Tenant{
		TenantID: id,
		IsSystem: isSystem,
	}
}

// buildIdentity creates an AccessIdentity linked to the given tenant.
func buildIdentity(tenantID int64, isSystem bool) AccessIdentity {
	return AccessIdentity{
		TenantID:       tenantID,
		TenantIsSystem: isSystem,
	}
}

// captureAuditLogger keeps every audit row a service writes. With db set, it
// also notes whether each row was written inside the transaction ctx carries.
type captureAuditLogger struct {
	entries []auditlog.LogEntry
	db      *gorm.DB
	inTx    []bool
}

func (c *captureAuditLogger) Log(ctx context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	if c.db != nil {
		_, tx := database.Conn(ctx, c.db).Statement.ConnPool.(gorm.TxCommitter)
		c.inTx = append(c.inTx, tx)
	}
	return nil
}

// testAudit is a service's required recorder, capturing into the logger.
func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// newTestTenantService builds the tenant service through its constructor.
func newTestTenantService(t *testing.T, d TenantServiceDeps) TenantService {
	t.Helper()
	if d.Audit == nil {
		d.Audit, _ = testAudit(t)
	}
	svc, err := NewTenantService(d)
	require.NoError(t, err)
	return svc
}

// newTestMemberService builds the member service through its constructor.
func newTestMemberService(t *testing.T, d TenantMemberServiceDeps) TenantMemberService {
	t.Helper()
	if d.Audit == nil {
		d.Audit, _ = testAudit(t)
	}
	svc, err := NewTenantMemberService(d)
	require.NoError(t, err)
	return svc
}
