package authevent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/datatypes"
)

// ---------------------------------------------------------------------------
// Mock: AuthEventRepository
// ---------------------------------------------------------------------------

type mockAuthEventRepo struct {
	createFn                     func(e *AuthEvent) (*AuthEvent, error)
	findPaginatedFn              func(filter AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error)
	findByUUIDAndTIDFn           func(uuid string, tenantID int64) (*AuthEvent, error)
	findByDateRangeFn            func(tenantID int64, from, to time.Time) ([]AuthEvent, error)
	deleteOlderThanFn            func(cutoff time.Time) (int64, error)
	deleteExpiredByAuditConfigFn func(now time.Time, defaultRetentionDays int) (int64, error)
	countByEventTypeFn           func(eventType string, tenantID int64) (int64, error)
	countByEventTypeSinceFn      func(eventType string, tenantID int64, since time.Time) (int64, error)
}

type mockAuditConfigReader struct {
	getFn func(ctx context.Context, tenantID int64) (map[string]any, error)
}

func (m *mockAuthEventRepo) Create(_ context.Context, e *AuthEvent) (*AuthEvent, error) {
	if m.createFn != nil {
		return m.createFn(e)
	}
	return e, nil
}
func (m *mockAuthEventRepo) CreateOrUpdate(_ context.Context, e *AuthEvent) (*AuthEvent, error) {
	return e, nil
}
func (m *mockAuthEventRepo) FindAll(_ ...string) ([]AuthEvent, error) { return nil, nil }
func (m *mockAuthEventRepo) FindByUUID(_ any, _ ...string) (*AuthEvent, error) {
	return nil, nil
}
func (m *mockAuthEventRepo) FindByUUIDs(_ []string, _ ...string) ([]AuthEvent, error) {
	return nil, nil
}
func (m *mockAuthEventRepo) FindByID(_ any, _ ...string) (*AuthEvent, error) {
	return nil, nil
}
func (m *mockAuthEventRepo) UpdateByUUID(_ context.Context, _ any, _ any) (*AuthEvent, error) {
	return nil, nil
}
func (m *mockAuthEventRepo) UpdateByID(_ context.Context, _ any, _ any) (*AuthEvent, error) {
	return nil, nil
}
func (m *mockAuthEventRepo) DeleteByUUID(_ context.Context, _ any) error { return nil }
func (m *mockAuthEventRepo) DeleteByID(_ context.Context, _ any) error   { return nil }
func (m *mockAuthEventRepo) Paginate(_ map[string]any, _ int, _ int, _ ...string) (*PaginationResult[AuthEvent], error) {
	return nil, nil
}
func (m *mockAuthEventRepo) FindPaginated(_ context.Context, filter AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
	if m.findPaginatedFn != nil {
		return m.findPaginatedFn(filter)
	}
	return &PaginationResult[AuthEvent]{}, nil
}
func (m *mockAuthEventRepo) FindByUUIDAndTenantID(_ context.Context, uid string, tid int64) (*AuthEvent, error) {
	if m.findByUUIDAndTIDFn != nil {
		return m.findByUUIDAndTIDFn(uid, tid)
	}
	return nil, nil
}
func (m *mockAuthEventRepo) FindByDateRange(_ context.Context, tid int64, from, to time.Time) ([]AuthEvent, error) {
	if m.findByDateRangeFn != nil {
		return m.findByDateRangeFn(tid, from, to)
	}
	return nil, nil
}
func (m *mockAuthEventRepo) DeleteOlderThan(_ context.Context, cutoff time.Time) (int64, error) {
	if m.deleteOlderThanFn != nil {
		return m.deleteOlderThanFn(cutoff)
	}
	return 0, nil
}
func (m *mockAuthEventRepo) DeleteExpiredByAuditConfig(_ context.Context, now time.Time, defaultRetentionDays int) (int64, error) {
	if m.deleteExpiredByAuditConfigFn != nil {
		return m.deleteExpiredByAuditConfigFn(now, defaultRetentionDays)
	}
	return 0, nil
}
func (m *mockAuthEventRepo) CountByEventTypeSince(_ context.Context, eventType string, tenantID int64, since time.Time) (int64, error) {
	return m.countByEventTypeSinceFn(eventType, tenantID, since)
}
func (m *mockAuthEventRepo) CountByEventType(_ context.Context, eventType string, tenantID int64) (int64, error) {
	if m.countByEventTypeFn != nil {
		return m.countByEventTypeFn(eventType, tenantID)
	}
	return 0, nil
}

func (m *mockAuditConfigReader) GetAuditConfig(ctx context.Context, tenantID int64) (map[string]any, error) {
	if m.getFn != nil {
		return m.getFn(ctx, tenantID)
	}
	return map[string]any{"enabled": true, "pii_masking": true, "log_level": "info"}, nil
}

// ---------------------------------------------------------------------------
// Log
// ---------------------------------------------------------------------------

func TestAuthEventService_Log(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var created *AuthEvent
		repo := &mockAuthEventRepo{
			createFn: func(e *AuthEvent) (*AuthEvent, error) {
				created = e
				return e, nil
			},
		}
		svc := NewAuthEventService(repo)
		svc.Log(context.Background(), AuthEventInput{
			TenantID:  1,
			IPAddress: "10.0.0.1",
			Category:  AuthEventCategoryAuthn,
			EventType: AuthEventTypeLoginSuccess,
			Severity:  AuthEventSeverityInfo,
			Result:    AuthEventResultSuccess,
		})
		require.NotNil(t, created)
		assert.Equal(t, int64(1), created.TenantID)
		assert.Equal(t, "10.0.0.1", created.IPAddress)
		assert.Equal(t, AuthEventCategoryAuthn, created.Category)
		assert.Equal(t, AuthEventTypeLoginSuccess, created.EventType)
	})

	t.Run("repo error logged but not propagated", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			createFn: func(_ *AuthEvent) (*AuthEvent, error) {
				return nil, errors.New("db error")
			},
		}
		svc := NewAuthEventService(repo)
		// Should not panic — errors are swallowed
		svc.Log(context.Background(), AuthEventInput{
			TenantID:  1,
			IPAddress: "10.0.0.1",
			Category:  AuthEventCategoryAuthn,
			EventType: AuthEventTypeLoginFail,
			Severity:  AuthEventSeverityWarn,
			Result:    AuthEventResultFailure,
		})
	})

	t.Run("optional fields passed through", func(t *testing.T) {
		var created *AuthEvent
		actorID := int64(42)
		targetID := int64(99)
		desc := "test description"
		reason := "bad credentials"
		ua := "TestAgent/1.0"
		repo := &mockAuthEventRepo{
			createFn: func(e *AuthEvent) (*AuthEvent, error) {
				created = e
				return e, nil
			},
		}
		svc := NewAuthEventService(repo)
		svc.Log(context.Background(), AuthEventInput{
			TenantID:     1,
			ActorUserID:  &actorID,
			TargetUserID: &targetID,
			IPAddress:    "10.0.0.1",
			UserAgent:    &ua,
			Category:     AuthEventCategoryUser,
			EventType:    AuthEventTypeUserDeleted,
			Severity:     AuthEventSeverityCritical,
			Result:       AuthEventResultSuccess,
			Description:  &desc,
			ErrorReason:  &reason,
			Metadata:     datatypes.JSON([]byte(`{"key":"val"}`)),
		})
		require.NotNil(t, created)
		assert.Equal(t, &actorID, created.ActorUserID)
		assert.Equal(t, &targetID, created.TargetUserID)
		assert.Equal(t, &ua, created.UserAgent)
		assert.Equal(t, &desc, created.Description)
		assert.Equal(t, &reason, created.ErrorReason)
		assert.NotNil(t, created.Metadata)
	})

	t.Run("trace ID extracted from context", func(t *testing.T) {
		var created *AuthEvent
		repo := &mockAuthEventRepo{
			createFn: func(e *AuthEvent) (*AuthEvent, error) {
				created = e
				return e, nil
			},
		}
		svc := NewAuthEventService(repo)

		traceID, _ := trace.TraceIDFromHex("0102030405060708090a0b0c0d0e0f10")
		spanID, _ := trace.SpanIDFromHex("0102030405060708")
		sc := trace.NewSpanContext(trace.SpanContextConfig{
			TraceID:    traceID,
			SpanID:     spanID,
			TraceFlags: trace.FlagsSampled,
		})
		ctx := trace.ContextWithSpanContext(context.Background(), sc)

		svc.Log(ctx, AuthEventInput{
			TenantID:  1,
			IPAddress: "10.0.0.1",
			Category:  AuthEventCategoryAuthn,
			EventType: AuthEventTypeLoginSuccess,
			Severity:  AuthEventSeverityInfo,
			Result:    AuthEventResultSuccess,
		})
		require.NotNil(t, created)
		require.NotNil(t, created.TraceID)
		assert.Equal(t, "0102030405060708090a0b0c0d0e0f10", *created.TraceID)
	})

	t.Run("tenant audit config disabled skips persistence", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			createFn: func(_ *AuthEvent) (*AuthEvent, error) {
				t.Fatal("Create should not be called when audit logging is disabled")
				return nil, nil
			},
		}
		reader := &mockAuditConfigReader{
			getFn: func(context.Context, int64) (map[string]any, error) {
				return map[string]any{"enabled": false}, nil
			},
		}
		svc := NewAuthEventService(repo, reader)

		svc.Log(context.Background(), AuthEventInput{
			TenantID:  1,
			Category:  AuthEventCategoryAuthn,
			EventType: AuthEventTypeLoginSuccess,
			Severity:  AuthEventSeverityInfo,
			Result:    AuthEventResultSuccess,
		})
	})

	t.Run("tenant audit config filters event type and severity", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			createFn: func(_ *AuthEvent) (*AuthEvent, error) {
				t.Fatal("Create should not be called for filtered events")
				return nil, nil
			},
		}
		reader := &mockAuditConfigReader{
			getFn: func(context.Context, int64) (map[string]any, error) {
				return map[string]any{
					"enabled":     true,
					"event_types": []any{AuthEventTypeLoginSuccess},
					"log_level":   "warn",
				}, nil
			},
		}
		svc := NewAuthEventService(repo, reader)

		svc.Log(context.Background(), AuthEventInput{
			TenantID:  1,
			Category:  AuthEventCategoryAuthn,
			EventType: AuthEventTypeLoginFail,
			Severity:  AuthEventSeverityCritical,
			Result:    AuthEventResultFailure,
		})
		svc.Log(context.Background(), AuthEventInput{
			TenantID:  1,
			Category:  AuthEventCategoryAuthn,
			EventType: AuthEventTypeLoginSuccess,
			Severity:  AuthEventSeverityInfo,
			Result:    AuthEventResultSuccess,
		})
	})

	t.Run("tenant audit config controls pii masking", func(t *testing.T) {
		var created *AuthEvent
		desc := "user alice@example.com logged in"
		repo := &mockAuthEventRepo{
			createFn: func(e *AuthEvent) (*AuthEvent, error) {
				created = e
				return e, nil
			},
		}
		reader := &mockAuditConfigReader{
			getFn: func(context.Context, int64) (map[string]any, error) {
				return map[string]any{"enabled": true, "pii_masking": false}, nil
			},
		}
		svc := NewAuthEventService(repo, reader)

		svc.Log(context.Background(), AuthEventInput{
			TenantID:    1,
			Category:    AuthEventCategoryAuthn,
			EventType:   AuthEventTypeLoginSuccess,
			Severity:    AuthEventSeverityInfo,
			Result:      AuthEventResultSuccess,
			Description: &desc,
			Metadata:    datatypes.JSON(`{"email":"alice@example.com"}`),
		})

		require.NotNil(t, created)
		require.NotNil(t, created.Description)
		assert.Equal(t, desc, *created.Description)
		assert.JSONEq(t, `{"email":"alice@example.com"}`, string(created.Metadata))
	})
}

// ---------------------------------------------------------------------------
// FindPaginated
// ---------------------------------------------------------------------------

func TestAuthEventService_FindPaginated(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		eventUUID := uuid.New()
		repo := &mockAuthEventRepo{
			findPaginatedFn: func(_ AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
				return &PaginationResult[AuthEvent]{
					Data: []AuthEvent{
						{AuthEventUUID: eventUUID, TenantID: 1, IPAddress: "10.0.0.1", Category: AuthEventCategoryAuthn, EventType: AuthEventTypeLoginSuccess, Severity: AuthEventSeverityInfo, Result: AuthEventResultSuccess, CreatedAt: time.Now()},
					},
					Total: 1, Page: 1, Limit: 10, TotalPages: 1,
				}, nil
			},
		}
		svc := NewAuthEventService(repo)
		tid := int64(1)
		result, err := svc.FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tid})
		require.NoError(t, err)
		require.Len(t, result.Data, 1)
		assert.Equal(t, eventUUID, result.Data[0].AuthEventUUID)
	})

	t.Run("capped total stays an estimate (DAT-025)", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			findPaginatedFn: func(_ AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
				return &PaginationResult[AuthEvent]{Total: 10000, Page: 1, Limit: 10, TotalPages: 1000, TotalIsEstimate: true}, nil
			},
		}
		tid := int64(1)
		result, err := NewAuthEventService(repo).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tid})
		require.NoError(t, err)
		assert.True(t, result.TotalIsEstimate)
		assert.Equal(t, int64(10000), result.Total)
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			findPaginatedFn: func(_ AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
				return nil, errors.New("query failed")
			},
		}
		svc := NewAuthEventService(repo)
		_, err := svc.FindPaginated(context.Background(), AuthEventRepositoryGetFilter{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to query auth events")
	})
}

// ---------------------------------------------------------------------------
// FindByUUID
// ---------------------------------------------------------------------------

func TestAuthEventService_FindByUUID(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		eventUUID := uuid.New()
		repo := &mockAuthEventRepo{
			findByUUIDAndTIDFn: func(uid string, tid int64) (*AuthEvent, error) {
				return &AuthEvent{
					AuthEventUUID: uuid.MustParse(uid),
					TenantID:      tid,
					IPAddress:     "10.0.0.1",
					Category:      AuthEventCategoryAuthn,
					EventType:     AuthEventTypeLoginSuccess,
					Severity:      AuthEventSeverityInfo,
					Result:        AuthEventResultSuccess,
				}, nil
			},
		}
		svc := NewAuthEventService(repo)
		result, err := svc.FindByUUID(context.Background(), 1, eventUUID)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, eventUUID, result.AuthEventUUID)
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			findByUUIDAndTIDFn: func(_ string, _ int64) (*AuthEvent, error) {
				return nil, nil
			},
		}
		svc := NewAuthEventService(repo)
		_, err := svc.FindByUUID(context.Background(), 1, uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			findByUUIDAndTIDFn: func(_ string, _ int64) (*AuthEvent, error) {
				return nil, errors.New("db error")
			},
		}
		svc := NewAuthEventService(repo)
		_, err := svc.FindByUUID(context.Background(), 1, uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to find auth event")
	})
}

// ---------------------------------------------------------------------------
// CountByEventType
// ---------------------------------------------------------------------------

func TestAuthEventService_CountByEventType(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			countByEventTypeFn: func(_ string, _ int64) (int64, error) {
				return 42, nil
			},
		}
		svc := NewAuthEventService(repo)
		count, err := svc.CountByEventType(context.Background(), AuthEventTypeLoginFail, 1)
		require.NoError(t, err)
		assert.Equal(t, int64(42), count)
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			countByEventTypeFn: func(_ string, _ int64) (int64, error) {
				return 0, errors.New("count failed")
			},
		}
		svc := NewAuthEventService(repo)
		_, err := svc.CountByEventType(context.Background(), AuthEventTypeLoginFail, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to count auth events by type")
	})
}

// ---------------------------------------------------------------------------
// DeleteOlderThan
// ---------------------------------------------------------------------------

func TestAuthEventService_DeleteOlderThan(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			deleteOlderThanFn: func(_ time.Time) (int64, error) {
				return 100, nil
			},
		}
		svc := NewAuthEventService(repo)
		count, err := svc.DeleteOlderThan(context.Background(), time.Now().Add(-365*24*time.Hour))
		require.NoError(t, err)
		assert.Equal(t, int64(100), count)
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &mockAuthEventRepo{
			deleteOlderThanFn: func(_ time.Time) (int64, error) {
				return 0, errors.New("delete failed")
			},
		}
		svc := NewAuthEventService(repo)
		_, err := svc.DeleteOlderThan(context.Background(), time.Now())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to delete old auth events")
	})
}

func TestAuthEventService_DeleteExpiredByAuditConfig(t *testing.T) {
	now := time.Now().UTC()
	repo := &mockAuthEventRepo{
		deleteExpiredByAuditConfigFn: func(gotNow time.Time, defaultRetentionDays int) (int64, error) {
			assert.Equal(t, now, gotNow)
			assert.Equal(t, 90, defaultRetentionDays)
			return 7, nil
		},
	}
	svc := NewAuthEventService(repo)
	deleter := svc.(interface {
		DeleteExpiredByAuditConfig(context.Context, time.Time) (int64, error)
	})

	count, err := deleter.DeleteExpiredByAuditConfig(context.Background(), now)

	require.NoError(t, err)
	assert.Equal(t, int64(7), count)
}

func TestAuthEventService_Shutdown(t *testing.T) {
	t.Run("shutdown is a safe no-op", func(t *testing.T) {
		svc := NewAuthEventService(&mockAuthEventRepo{})
		assert.NotPanics(t, func() { svc.Shutdown() })
	})
}

func TestNoopService(t *testing.T) {
	svc := NoopService()
	assert.NotNil(t, svc)

	svc.Log(context.Background(), AuthEventInput{})
	page, err := svc.FindPaginated(context.Background(), AuthEventRepositoryGetFilter{})
	require.NoError(t, err)
	assert.Empty(t, page.Data)

	event, err := svc.FindByUUID(context.Background(), 1, uuid.New())
	require.NoError(t, err)
	assert.Nil(t, event)

	count, err := svc.CountByEventType(context.Background(), AuthEventTypeLoginSuccess, 1)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)

	deleted, err := svc.DeleteOlderThan(context.Background(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(0), deleted)

	assert.NotPanics(t, func() { svc.Shutdown() })
}

func TestAuthEventService_CountByEventTypeSince_AsksTheRepository(t *testing.T) {
	since := time.Now().Add(-time.Hour)
	repo := &mockAuthEventRepo{countByEventTypeSinceFn: func(eventType string, tenantID int64, got time.Time) (int64, error) {
		assert.Equal(t, AuthEventTypeLoginSuccess, eventType)
		assert.Equal(t, int64(9), tenantID)
		assert.Equal(t, since, got)
		return 6, nil
	}}
	n, err := (&authEventService{authEventRepo: repo}).CountByEventTypeSince(context.Background(), AuthEventTypeLoginSuccess, 9, since)
	require.NoError(t, err)
	assert.Equal(t, int64(6), n)

	n, err = noopAuthEventService{}.CountByEventTypeSince(context.Background(), AuthEventTypeLoginSuccess, 9, since)
	require.NoError(t, err)
	assert.Zero(t, n)
}

// TestAuthEventService_ExportCSV covers the CSV branch of the export, the format
// name case- and space-insensitive.
func TestAuthEventService_ExportCSV(t *testing.T) {
	repo := &mockAuthEventRepo{
		findPaginatedFn: func(_ AuthEventRepositoryGetFilter) (*PaginationResult[AuthEvent], error) {
			return &PaginationResult[AuthEvent]{Data: []AuthEvent{
				{AuthEventUUID: uuid.New(), TenantID: 1, IPAddress: "10.0.0.1", Category: AuthEventCategoryAuthn, EventType: AuthEventTypeLoginSuccess, Severity: AuthEventSeverityInfo, Result: AuthEventResultSuccess, CreatedAt: time.Now()},
			}}, nil
		},
	}
	tid := int64(1)
	out, err := NewAuthEventService(repo).(*authEventService).Export(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tid}, " CSV ")
	require.NoError(t, err)
	assert.Equal(t, exportFormatCSV, out.Format)
	assert.Equal(t, "text/csv", out.ContentType)
	assert.Contains(t, string(out.Data), "10.0.0.1")
}
