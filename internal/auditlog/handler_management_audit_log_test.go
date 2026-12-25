package auditlog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type mockManagementAuditLogRepo struct {
	createFn                func(record *ManagementAuditLog) error
	findPaginatedFn         func(tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error)
	findByUUIDAndTenantIDFn func(auditLogUUID uuid.UUID, tenantID int64) (*ManagementAuditLog, error)
	resourceTypesFn         func(tenantID int64) ([]string, error)
	lastFilter              ManagementAuditLogFilter
	// estimate is what FindPaginated reports for the total (DAT-027).
	estimate bool
}

func (m *mockManagementAuditLogRepo) Create(_ context.Context, record *ManagementAuditLog) error {
	if m.createFn != nil {
		return m.createFn(record)
	}
	return nil
}

func (m *mockManagementAuditLogRepo) FindPaginated(_ context.Context, tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, bool, error) {
	m.lastFilter = filter
	if m.findPaginatedFn != nil {
		logs, total, err := m.findPaginatedFn(tenantID, filter)
		return logs, total, m.estimate, err
	}
	return nil, 0, false, nil
}

func (m *mockManagementAuditLogRepo) FindByUUIDAndTenantID(_ context.Context, auditLogUUID uuid.UUID, tenantID int64) (*ManagementAuditLog, error) {
	if m.findByUUIDAndTenantIDFn != nil {
		return m.findByUUIDAndTenantIDFn(auditLogUUID, tenantID)
	}
	return nil, nil
}

func (m *mockManagementAuditLogRepo) ListResourceTypes(_ context.Context, tenantID int64) ([]string, error) {
	if m.resourceTypesFn != nil {
		return m.resourceTypesFn(tenantID)
	}
	return nil, nil
}

func managementAuditLogRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	return middleware.WithAuthContext(req, &authctx.AuthContext{
		Tenant: &authctx.AuthTenant{TenantID: 42},
	})
}

func decodeResponseData(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	data, ok := body["data"].(map[string]any)
	require.True(t, ok)
	return data
}

func TestManagementAuditLogHandler_ListIncludesActorNames(t *testing.T) {
	entryUUID := uuid.New()
	actorName := "Jane Admin"
	actorUserID := int64(7)

	repo := &mockManagementAuditLogRepo{
		findPaginatedFn: func(tenantID int64, filter ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error) {
			require.Equal(t, int64(42), tenantID)
			return []ManagementAuditLog{
				{
					ManagementAuditLogUUID: entryUUID,
					TenantID:               &tenantID,
					ActorUserID:            &actorUserID,
					ActorUserName:          &actorName,
					Action:                 "user.updated",
					ResourceType:           "user",
					ResourceID:             "user-123",
					Changes:                datatypes.JSON(`{"after":{"status":"active"}}`),
					Outcome:                "success",
					CreatedAt:              time.Date(2026, 7, 24, 10, 0, 0, 0, time.UTC),
				},
			}, 1, nil
		},
	}

	rec := httptest.NewRecorder()
	NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).List(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log"))

	require.Equal(t, http.StatusOK, rec.Code)
	data := decodeResponseData(t, rec)
	rows := data["rows"].([]any)
	first := rows[0].(map[string]any)
	assert.Equal(t, "Jane Admin", first["actor_user_name"])
	assert.Nil(t, first["actor_user_id"], "internal integer id must never be serialized outbound")
	assert.Equal(t, float64(1), data["total_pages"])
}

func TestManagementAuditLogHandler_Get(t *testing.T) {
	entryUUID := uuid.New()

	t.Run("returns enriched audit log entry", func(t *testing.T) {
		clientName := "Auth Console"
		actorClientID := int64(11)
		repo := &mockManagementAuditLogRepo{
			findByUUIDAndTenantIDFn: func(auditLogUUID uuid.UUID, tenantID int64) (*ManagementAuditLog, error) {
				require.Equal(t, entryUUID, auditLogUUID)
				require.Equal(t, int64(42), tenantID)
				return &ManagementAuditLog{
					ManagementAuditLogUUID: entryUUID,
					TenantID:               &tenantID,
					ActorClientID:          &actorClientID,
					ActorClientName:        &clientName,
					Action:                 "client.updated",
					ResourceType:           "client",
					ResourceID:             "client-123",
					Changes:                datatypes.JSON(`{}`),
					Outcome:                "success",
					CreatedAt:              time.Date(2026, 7, 24, 10, 0, 0, 0, time.UTC),
				}, nil
			},
		}
		router := chi.NewRouter()
		router.Get("/management-audit-log/{audit_log_uuid}", NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).Get)

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/"+entryUUID.String()))

		require.Equal(t, http.StatusOK, rec.Code)
		data := decodeResponseData(t, rec)
		assert.Equal(t, "Auth Console", data["actor_client_name"])
		assert.Nil(t, data["actor_client_id"], "internal integer id must never be serialized outbound")
	})

	t.Run("rejects invalid UUID", func(t *testing.T) {
		router := chi.NewRouter()
		router.Get("/management-audit-log/{audit_log_uuid}", NewManagementAuditLogHandler(NewManagementAuditLogReader(&mockManagementAuditLogRepo{})).Get)

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/not-a-uuid"))

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("returns not found when the entry does not belong to tenant", func(t *testing.T) {
		repo := &mockManagementAuditLogRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*ManagementAuditLog, error) {
				return nil, nil
			},
		}
		router := chi.NewRouter()
		router.Get("/management-audit-log/{audit_log_uuid}", NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).Get)

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/"+entryUUID.String()))

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("returns server error when repository fails", func(t *testing.T) {
		repo := &mockManagementAuditLogRepo{
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*ManagementAuditLog, error) {
				return nil, errors.New("db down")
			},
		}
		router := chi.NewRouter()
		router.Get("/management-audit-log/{audit_log_uuid}", NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).Get)

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/"+entryUUID.String()))

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

// DAT-027: the total is exact below the cap and a lower bound above it, flagged
// total_is_estimate so the console shows "10,000+".
func TestManagementAuditLogHandler_List_TotalIsEstimate(t *testing.T) {
	list := func(t *testing.T, total int64, estimate bool) map[string]any {
		t.Helper()
		repo := &mockManagementAuditLogRepo{
			estimate: estimate,
			findPaginatedFn: func(int64, ManagementAuditLogFilter) ([]ManagementAuditLog, int64, error) {
				return nil, total, nil
			},
		}
		rec := httptest.NewRecorder()
		NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).List(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log?limit=20"))
		require.Equal(t, http.StatusOK, rec.Code)
		return decodeResponseData(t, rec)
	}

	t.Run("below the cap the total is exact and no flag is sent", func(t *testing.T) {
		data := list(t, 41, false)
		assert.Equal(t, float64(41), data["total"])
		assert.Equal(t, float64(3), data["total_pages"])
		assert.NotContains(t, data, "total_is_estimate")
	})
	t.Run("past the cap the total is the cap and flagged", func(t *testing.T) {
		data := list(t, 10000, true)
		assert.Equal(t, float64(10000), data["total"])
		assert.Equal(t, true, data["total_is_estimate"])
		assert.Equal(t, float64(500), data["total_pages"])
	})
}

// UIX-275: one `search` term reaches the repository filter; an over-long one is refused.
func TestManagementAuditLogHandler_List_Search(t *testing.T) {
	t.Run("passes the term to the filter", func(t *testing.T) {
		repo := &mockManagementAuditLogRepo{}
		rec := httptest.NewRecorder()
		NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).List(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log?search=role"))
		require.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, repo.lastFilter.Search)
		assert.Equal(t, "role", *repo.lastFilter.Search)
	})
	t.Run("rejects a term over 100 characters", func(t *testing.T) {
		repo := &mockManagementAuditLogRepo{}
		rec := httptest.NewRecorder()
		long := strings.Repeat("a", 101)
		NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).List(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log?search="+long))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

// UIX-274: the Resource filter is sourced from the resource types the log holds.
func TestManagementAuditLogHandler_ResourceTypes(t *testing.T) {
	t.Run("returns the distinct types", func(t *testing.T) {
		repo := &mockManagementAuditLogRepo{resourceTypesFn: func(tenantID int64) ([]string, error) {
			require.Equal(t, int64(42), tenantID)
			return []string{"profile", "route"}, nil
		}}
		rec := httptest.NewRecorder()
		NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).ResourceTypes(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/resource-types"))
		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Data []string `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, []string{"profile", "route"}, body.Data)
	})
	t.Run("an empty log is an empty array", func(t *testing.T) {
		rec := httptest.NewRecorder()
		NewManagementAuditLogHandler(NewManagementAuditLogReader(&mockManagementAuditLogRepo{})).ResourceTypes(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/resource-types"))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"data":[]`)
	})
	t.Run("a repository error is a 500", func(t *testing.T) {
		repo := &mockManagementAuditLogRepo{resourceTypesFn: func(int64) ([]string, error) { return nil, errors.New("boom") }}
		rec := httptest.NewRecorder()
		NewManagementAuditLogHandler(NewManagementAuditLogReader(repo)).ResourceTypes(rec, managementAuditLogRequest(http.MethodGet, "/management-audit-log/resource-types"))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
	t.Run("no tenant in context is refused", func(t *testing.T) {
		rec := httptest.NewRecorder()
		NewManagementAuditLogHandler(NewManagementAuditLogReader(&mockManagementAuditLogRepo{})).ResourceTypes(rec, httptest.NewRequest(http.MethodGet, "/management-audit-log/resource-types", nil))
		assert.GreaterOrEqual(t, rec.Code, 400)
	})
}
