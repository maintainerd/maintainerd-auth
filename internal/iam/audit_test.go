package iam

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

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

// txTestAudit is testAudit for a service on db: the logger notes inTx.
func txTestAudit(t *testing.T, db *gorm.DB) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{db: db}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// testAudit is a service's required recorder, capturing into the logger.
func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// discardAudit is the recorder of tests that do not look at audit rows.
func discardAudit() *auditlog.Recorder {
	rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
	if err != nil {
		panic(err)
	}
	return rec
}

// The mustNew*Service helpers build a service through its constructor and
// supply a discarding recorder when the test sets none.

func mustNewAPIService(d APIServiceDeps) APIService {
	if d.Audit == nil {
		d.Audit = discardAudit()
	}
	if d.EventService == nil {
		// Production always wires one, so its Emit runs inside each transaction.
		d.EventService = &recordingEventService{}
	}
	return must(NewAPIService(d))
}

func mustNewPermissionService(d PermissionServiceDeps) PermissionService {
	if d.Audit == nil {
		d.Audit = discardAudit()
	}
	if d.EventService == nil {
		// Production always wires one, so its Emit runs inside each transaction.
		d.EventService = &recordingEventService{}
	}
	return must(NewPermissionService(d))
}

func mustNewPolicyService(d PolicyServiceDeps) PolicyService {
	if d.Audit == nil {
		d.Audit = discardAudit()
	}
	if d.EventService == nil {
		// Production always wires one, so its Emit runs inside each transaction.
		d.EventService = &recordingEventService{}
	}
	return must(NewPolicyService(d))
}

func mustNewRoleService(d RoleServiceDeps) RoleService {
	if d.Audit == nil {
		d.Audit = discardAudit()
	}
	if d.EventService == nil {
		// Production always wires one, so its Emit runs inside each transaction.
		d.EventService = &recordingEventService{}
	}
	return must(NewRoleService(d))
}

func mustNewServiceService(d ServiceServiceDeps) ServiceService {
	if d.Audit == nil {
		d.Audit = discardAudit()
	}
	if d.EventService == nil {
		// Production always wires one, so its Emit runs inside each transaction.
		d.EventService = &recordingEventService{}
	}
	return must(NewServiceService(d))
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// ARC-002: audit is a required dependency, so a forgotten wiring fails at
// boot instead of silently recording nothing.
func TestNewIAMServices_RequireAnAuditRecorder(t *testing.T) {
	_, err := NewAPIService(APIServiceDeps{})
	require.Error(t, err)
	_, err = NewPermissionService(PermissionServiceDeps{})
	require.Error(t, err)
	_, err = NewPolicyService(PolicyServiceDeps{})
	require.Error(t, err)
	_, err = NewRoleService(RoleServiceDeps{})
	require.Error(t, err)
	_, err = NewServiceService(ServiceServiceDeps{})
	require.Error(t, err)
}

// ARC-003: the collaborators that used to arrive through package setters are
// deps fields, and an unset invalidator is the no-op one rather than nil.
func TestNewIAMServices_WireTheirDeps(t *testing.T) {
	rec := discardAudit()
	hist, dir, users, rp := &mockHistoryRepo{}, &stubTenantDirectory{}, &mockActorReader{}, &mockRolePolicyRepo{}
	pol := must(NewPolicyService(PolicyServiceDeps{History: hist, TenantDirectory: dir, Actors: users, RolePolicyRepo: rp, Audit: rec})).(*policyService)
	require.Same(t, hist, pol.historyRepo)
	require.Same(t, dir, pol.tenantDirectory)
	require.Same(t, users, pol.actors)
	require.Same(t, rp, pol.rolePolicyRepo)
	require.IsType(t, noopAuthorizationTokenInvalidator{}, pol.authzInvalidator)

	policies := &mockPolicyRepo{}
	role := must(NewRoleService(RoleServiceDeps{PolicyRepo: policies, RolePolicyRepo: rp, Audit: rec})).(*roleService)
	require.Same(t, policies, role.policyRepo)
	require.Same(t, rp, role.rolePolicyRepo)

	inv := &recordingAuthzInvalidator{}
	svc := must(NewServiceService(ServiceServiceDeps{Actors: users, AuthzInvalidator: inv, Audit: rec})).(*serviceService)
	require.Same(t, users, svc.actors)
	require.Same(t, inv, svc.authzInvalidator)
	api := must(NewAPIService(APIServiceDeps{AuthzInvalidator: inv, Audit: rec})).(*apiService)
	require.Same(t, inv, api.authzInvalidator)
}
