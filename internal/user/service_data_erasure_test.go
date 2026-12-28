package user

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockErasureRepo is a function-field mock of DataErasureRequestRepository.
type mockErasureRepo struct {
	createFn         func(*DataErasureRequest) (*DataErasureRequest, error)
	findActiveFn     func(int64) (*DataErasureRequest, error)
	findDueFn        func(time.Time, int) ([]DataErasureRequest, error)
	markInProgressFn func(int64, time.Time) (int64, error)
	markCompletedFn  func(int64, time.Time) error
	markPendingFn    func(int64) error
	cancelPendingFn  func(int64) (int64, error)
}

func (m *mockErasureRepo) CancelPendingByUserID(_ context.Context, _, userID int64) (int64, error) {
	if m.cancelPendingFn != nil {
		return m.cancelPendingFn(userID)
	}
	return 1, nil
}

func (m *mockErasureRepo) Create(_ context.Context, e *DataErasureRequest) (*DataErasureRequest, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockErasureRepo) CreateOrUpdate(_ context.Context, e *DataErasureRequest) (*DataErasureRequest, error) {
	return e, nil
}
func (m *mockErasureRepo) FindActiveByUserID(_ context.Context, userID int64) (*DataErasureRequest, error) {
	if m.findActiveFn != nil {
		return m.findActiveFn(userID)
	}
	return nil, nil
}
func (m *mockErasureRepo) FindDueForProcessing(_ context.Context, now, _ time.Time, limit int) ([]DataErasureRequest, error) {
	if m.findDueFn != nil {
		return m.findDueFn(now, limit)
	}
	return nil, nil
}
func (m *mockErasureRepo) MarkInProgress(_ context.Context, id int64, at, _ time.Time) (int64, error) {
	if m.markInProgressFn != nil {
		return m.markInProgressFn(id, at)
	}
	return 1, nil
}
func (m *mockErasureRepo) MarkCompleted(_ context.Context, id int64, at time.Time) error {
	if m.markCompletedFn != nil {
		return m.markCompletedFn(id, at)
	}
	return nil
}
func (m *mockErasureRepo) MarkPending(_ context.Context, id int64) error {
	if m.markPendingFn != nil {
		return m.markPendingFn(id)
	}
	return nil
}

// mockAnonymizer is a function-field mock of UserAnonymizer.
type mockAnonymizer struct {
	fn func(int64) error
}

func (m *mockAnonymizer) AnonymizeUser(_ context.Context, userID int64) error {
	if m.fn != nil {
		return m.fn(userID)
	}
	return nil
}

func TestDataErasureService_RequestErasure(t *testing.T) {
	t.Run("creates a new pending request scheduled ~30 days out", func(t *testing.T) {
		var created *DataErasureRequest
		repo := &mockErasureRepo{createFn: func(e *DataErasureRequest) (*DataErasureRequest, error) {
			created = e
			e.DataErasureRequestID = 1
			return e, nil
		}}
		svc := newErasureSvc(t, DataErasureServiceDeps{Repo: repo, Anonymizer: &mockAnonymizer{}})
		res, err := svc.RequestErasure(context.Background(), RequestErasureInput{TenantID: 1, UserID: 9, Reason: "gdpr"})
		assert.NoError(t, err)
		assert.Equal(t, "pending", res.Status)
		assert.Equal(t, "gdpr", created.Reason)
		// scheduled ~30 days out.
		delta := time.Until(created.ScheduledAt)
		assert.Greater(t, delta, 29*24*time.Hour)
		assert.Less(t, delta, 31*24*time.Hour)
	})

	// IDP-019: the subject hears about an admin-requested erasure before it runs.
	t.Run("an admin request emails the subject; one without an admin does not", func(t *testing.T) {
		sent := captureSecurityNotices(t)
		svc := newErasureSvc(t, DataErasureServiceDeps{Repo: &mockErasureRepo{}, Anonymizer: &mockAnonymizer{}, Mailer: email.NewMailer(nil, nil, nil)})
		admin := int64(5)

		_, err := svc.RequestErasure(context.Background(), RequestErasureInput{TenantID: 1, UserID: 9, RequestedByAdminID: &admin, NotifyEmail: "subject@example.com"})
		require.NoError(t, err)
		_, err = svc.RequestErasure(context.Background(), RequestErasureInput{TenantID: 1, UserID: 10, NotifyEmail: "self@example.com"})
		require.NoError(t, err)

		require.Len(t, *sent, 1)
		assert.Equal(t, "subject@example.com", (*sent)[0].To)
		assert.Contains(t, (*sent)[0].BodyPlain, email.NoticeErasureRequested)
	})

	t.Run("is idempotent when a pending request already exists", func(t *testing.T) {
		existing := &DataErasureRequest{DataErasureRequestID: 3, Status: "pending"}
		createCalled := false
		repo := &mockErasureRepo{
			findActiveFn: func(int64) (*DataErasureRequest, error) { return existing, nil },
			createFn: func(e *DataErasureRequest) (*DataErasureRequest, error) {
				createCalled = true
				return e, nil
			},
		}
		svc := newErasureSvc(t, DataErasureServiceDeps{Repo: repo, Anonymizer: &mockAnonymizer{}})
		res, err := svc.RequestErasure(context.Background(), RequestErasureInput{TenantID: 1, UserID: 9})
		assert.NoError(t, err)
		assert.Equal(t, "pending", res.Status)
		assert.False(t, createCalled, "must not create a second request")
	})
}

func TestDataErasureService_ProcessPendingErasureRequests(t *testing.T) {
	t.Run("anonymizes due requests and marks completed", func(t *testing.T) {
		completed := false
		repo := &mockErasureRepo{
			findDueFn: func(time.Time, int) ([]DataErasureRequest, error) {
				return []DataErasureRequest{{DataErasureRequestID: 1, TenantID: 3, UserID: 42}}, nil
			},
			markCompletedFn: func(int64, time.Time) error { completed = true; return nil },
		}
		anonymizedUser := int64(0)
		anon := &mockAnonymizer{fn: func(userID int64) error { anonymizedUser = userID; return nil }}
		events := &recordingAuthEvents{}
		svc := newErasureSvc(t, DataErasureServiceDeps{Repo: repo, Anonymizer: anon, Events: events})
		assert.NoError(t, svc.ProcessPendingErasureRequests(context.Background()))
		assert.Equal(t, int64(42), anonymizedUser)
		assert.True(t, completed)
		// D9: the erasure leaves an auth event about the erased account.
		require.Len(t, events.events, 1)
		assert.Equal(t, authevent.AuthEventTypeUserErased, events.events[0].EventType)
		assert.Equal(t, int64(3), events.events[0].TenantID)
		assert.Equal(t, int64(42), *events.events[0].TargetUserID)
	})

	// IDP-019: a request another worker already claimed is not anonymized twice.
	t.Run("a request claimed elsewhere is skipped", func(t *testing.T) {
		repo := &mockErasureRepo{
			findDueFn: func(time.Time, int) ([]DataErasureRequest, error) {
				return []DataErasureRequest{{DataErasureRequestID: 1, UserID: 42}}, nil
			},
			markInProgressFn: func(int64, time.Time) (int64, error) { return 0, nil },
		}
		anon := &mockAnonymizer{fn: func(int64) error { t.Fatal("must not anonymize an unclaimed request"); return nil }}
		assert.NoError(t, newErasureSvc(t, DataErasureServiceDeps{Repo: repo, Anonymizer: anon}).ProcessPendingErasureRequests(context.Background()))
	})

	t.Run("reverts to pending when anonymize fails (no 'failed' status)", func(t *testing.T) {
		reverted := false
		completed := false
		repo := &mockErasureRepo{
			findDueFn: func(time.Time, int) ([]DataErasureRequest, error) {
				return []DataErasureRequest{{DataErasureRequestID: 1, UserID: 42}}, nil
			},
			markPendingFn:   func(int64) error { reverted = true; return nil },
			markCompletedFn: func(int64, time.Time) error { completed = true; return nil },
		}
		anon := &mockAnonymizer{fn: func(int64) error { return assert.AnError }}
		events := &recordingAuthEvents{}
		svc := newErasureSvc(t, DataErasureServiceDeps{Repo: repo, Anonymizer: anon, Events: events})
		assert.NoError(t, svc.ProcessPendingErasureRequests(context.Background()))
		assert.Empty(t, events.events, "no erase event for an erasure that did not run")
		assert.True(t, reverted, "failed request must revert to pending for retry")
		assert.False(t, completed, "failed request must not be marked completed")
	})
}

// newErasureSvc builds the service with a discarding recorder unless d has one.
func newErasureSvc(t *testing.T, d DataErasureServiceDeps) DataErasureService {
	t.Helper()
	if d.Audit == nil {
		d.Audit, _ = testAudit(t)
	}
	svc, err := NewDataErasureService(d)
	require.NoError(t, err)
	return svc
}

// An admin sees a scheduled erasure and can take it back until it starts.
func TestDataErasureService_SeeAndCancel(t *testing.T) {
	subject, admin := uuid.New(), int64(5)
	scheduled := time.Now().Add(time.Hour)
	target := &User{UserID: 9, UserUUID: subject, TenantID: 1}
	users := &mockUserRepo{
		findByUUIDIncludingDeletedFn: func(uuid.UUID) (*User, error) { return target, nil },
		findByIDFn:                   func(any, ...string) (*User, error) { return target, nil },
	}
	repo := &mockErasureRepo{findActiveFn: func(int64) (*DataErasureRequest, error) {
		return &DataErasureRequest{Status: "pending", ScheduledAt: scheduled}, nil
	}}
	svc := newErasureSvc(t, DataErasureServiceDeps{Users: users, Repo: repo, Anonymizer: &mockAnonymizer{}})
	in := AdminErasureInput{TenantID: 1, UserUUID: subject, ActorUserID: admin}

	got, err := svc.ActiveErasure(context.Background(), 1, subject)
	require.NoError(t, err)
	assert.Equal(t, scheduled, got.ScheduledAt)
	_, err = svc.ActiveErasure(context.Background(), 2, subject)
	require.Error(t, err, "another tenant's user looks missing")

	require.NoError(t, svc.CancelErasureByAdmin(context.Background(), in))

	target.DeletionScheduledFor = &scheduled
	require.ErrorContains(t, svc.CancelErasureByAdmin(context.Background(), in), "cancel the account deletion")
}
