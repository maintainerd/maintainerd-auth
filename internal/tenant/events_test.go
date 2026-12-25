package tenant

import (
	"context"
	"errors"
	"fmt"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/event"
)

// recordingEvents records every emitted event into a shared log.
type recordingEvents struct {
	log    *[]string
	events []*event.IntegrationEvent
}

func (r *recordingEvents) Emit(_ context.Context, e *event.IntegrationEvent) (*event.IntegrationEvent, error) {
	*r.log = append(*r.log, fmt.Sprintf("emit %s@%d", e.EventType, e.TenantID))
	r.events = append(r.events, e)
	return e, nil
}
func (r *recordingEvents) Shutdown() {}

// recordingUoW runs fn on a transaction whose cascade is recorded in the log.
type recordingUoW struct {
	repo       TenantRepository
	memberRepo TenantMemberRepository
	log        *[]string
}

func (u *recordingUoW) Do(ctx context.Context, fn func(ctx context.Context, tx Transaction) error) error {
	return fn(ctx, &recordingTx{directTransaction{tenantRepo: u.repo, tenantMemberRepo: u.memberRepo}, u.log})
}

type recordingTx struct {
	directTransaction
	log *[]string
}

func (t *recordingTx) DeleteTenantCascade(context.Context, int64) error {
	*t.log = append(*t.log, "cascade")
	return nil
}

// MTN-013: tenant lifecycle events also reach the root tenant (999 in the
// mock), the copy naming the tenant, and tenant.deleted leaves before the
// cascade removes the tenant's webhook endpoints.
func TestTenantEvents_ReachTheRootTenant(t *testing.T) {
	tenantUUID := uuid.New()
	repo := &mockTenantRepo{findByUUIDFn: func(any, ...string) (*Tenant, error) {
		return &Tenant{TenantID: 5, TenantUUID: tenantUUID, Name: "acme", Status: "active"}, nil
	}, findByIDFn: func(any, ...string) (*Tenant, error) {
		return &Tenant{TenantID: 5, TenantUUID: tenantUUID}, nil
	}}

	t.Run("status change goes to the tenant and the root", func(t *testing.T) {
		var log []string
		ev := &recordingEvents{log: &log}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        &recordingUoW{repo: repo, log: &log},
			Events:     ev,
		})
		_, err := svc.SetStatusByUUID(context.Background(), tenantUUID, "inactive")
		require.NoError(t, err)
		assert.Equal(t, []string{"emit tenant.status_changed@5", "emit tenant.status_changed@999"}, log)
		assert.JSONEq(t, fmt.Sprintf(`{"tenant_uuid":%q}`, tenantUUID), string(ev.events[1].Payload))
	})

	t.Run("delete emits before the cascade", func(t *testing.T) {
		var log []string
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        &recordingUoW{repo: repo, log: &log},
			Events:     &recordingEvents{log: &log},
		})
		_, err := svc.DeleteByUUID(context.Background(), tenantUUID, 1)
		require.NoError(t, err)
		assert.Equal(t, []string{"emit tenant.deleted@5", "emit tenant.deleted@999", "cascade"}, log)
	})

	t.Run("an event about the root is written once", func(t *testing.T) {
		var log []string
		rootRow := func(any, ...string) (*Tenant, error) {
			return &Tenant{TenantID: 999, IsSystem: true, Name: "platform", Status: "active"}, nil
		}
		root := &mockTenantRepo{findByUUIDFn: rootRow, findByIDFn: rootRow}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: root,
			UOW:        &recordingUoW{repo: root, log: &log},
			Events:     &recordingEvents{log: &log},
		})
		_, err := svc.Update(context.Background(), uuid.New(), "platform", "Platform", "", "active")
		require.NoError(t, err)
		assert.Equal(t, []string{"emit tenant.updated@999"}, log)
	})
}

// failingEvents records the event it was asked to write and fails the write.
type failingEvents struct {
	err       error
	attempted []string
}

func (f *failingEvents) Emit(_ context.Context, e *event.IntegrationEvent) (*event.IntegrationEvent, error) {
	f.attempted = append(f.attempted, e.EventType)
	return nil, f.err
}
func (f *failingEvents) Shutdown() {}

// ADR-0005: the outbox write shares the mutation's transaction, so a failed
// Emit fails the call and rolls the mutation back.
func TestTenantEvents_EmitErrorRollsBack(t *testing.T) {
	emitErr := errors.New("outbox down")

	t.Run("create", func(t *testing.T) {
		repo := &mockTenantRepo{findByUUIDFn: func(any, ...string) (*Tenant, error) { return newTenant(1, "acme"), nil }}
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		ev := &failingEvents{err: emitErr}
		svc := newTestTenantService(t, TenantServiceDeps{
			TenantRepo: repo,
			UOW:        NewGormUnitOfWork(db, repo, &mockTenantMemberRepo{}, testCascadeModels()),
			Events:     ev,
		})

		res, err := svc.Create(context.Background(), "acme", "Acme Corp", "desc")
		require.ErrorIs(t, err, emitErr)
		assert.Nil(t, res)
		assert.Equal(t, []string{event.EventTypeTenantCreated}, ev.attempted)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("member delete", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE users SET status`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE user_sessions`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`UPDATE oauth_refresh_tokens`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectRollback()
		memberRepo := &mockTenantMemberRepo{
			findByTenantMemberUUIDFn: func(i uuid.UUID) (*TenantMember, error) {
				return &TenantMember{TenantMemberUUID: i, TenantID: 1, UserID: 42}, nil
			},
		}
		ev := &failingEvents{err: emitErr}
		rec, err := auditlog.NewRecorder(&captureAuditLogger{}, nil)
		require.NoError(t, err)
		svc, err := NewTenantMemberService(TenantMemberServiceDeps{
			MemberRepo: memberRepo,
			Users:      &mockUserRepo{},
			TenantRepo: &mockTenantRepo{},
			UOW:        NewGormUnitOfWork(db, &mockTenantRepo{}, memberRepo, nil),
			Events:     ev,
			Audit:      rec,
		})
		require.NoError(t, err)

		err = svc.DeleteByUUID(rootITOn(1), 1, uuid.New(), 99)
		require.ErrorIs(t, err, emitErr)
		assert.Equal(t, []string{event.EventTypeTenantMemberRemoved}, ev.attempted)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
