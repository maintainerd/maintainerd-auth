package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockDeliveryHistoryService struct {
	listByEndpointFn func(tenantID int64, endpointUUID uuid.UUID, limit int) ([]DeliveryHistory, error)
	calls            int
}

func (m *mockDeliveryHistoryService) ListByEndpoint(_ context.Context, tenantID int64, endpointUUID uuid.UUID, limit int) ([]DeliveryHistory, error) {
	m.calls++
	return m.listByEndpointFn(tenantID, endpointUUID, limit)
}

type deliveriesEnvelope struct {
	Success bool                         `json:"success"`
	Data    []DeliveryHistoryResponseDTO `json:"data"`
	Message string                       `json:"message"`
	Error   string                       `json:"error"`
}

func TestDeliveryHistoryHandler_GetDeliveries(t *testing.T) {
	epUUID := uuid.New()
	get := func(svc DeliveryHistoryService, target string, tenant bool, param string) (*httptest.ResponseRecorder, deliveriesEnvelope) {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		if tenant {
			r = withTenant(r)
		}
		if param != "" {
			r = withChiParam(r, "webhook_endpoint_uuid", param)
		}
		w := httptest.NewRecorder()
		NewDeliveryHistoryHandler(svc).GetDeliveries(w, r)
		var env deliveriesEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		return w, env
	}

	t.Run("no tenant returns 401", func(t *testing.T) {
		svc := &mockDeliveryHistoryService{}
		w, _ := get(svc, "/", false, epUUID.String())
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Zero(t, svc.calls)
	})

	t.Run("invalid endpoint UUID returns 400", func(t *testing.T) {
		svc := &mockDeliveryHistoryService{}
		w, env := get(svc, "/", true, "not-a-uuid")
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, "Invalid webhook endpoint UUID", env.Error)
		assert.Zero(t, svc.calls)
	})

	t.Run("endpoint of another tenant returns 404", func(t *testing.T) {
		svc := &mockDeliveryHistoryService{listByEndpointFn: func(int64, uuid.UUID, int) ([]DeliveryHistory, error) {
			return nil, errEndpointNotFound
		}}
		w, env := get(svc, "/", true, epUUID.String())
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Equal(t, "Webhook endpoint not found", env.Error)
	})

	t.Run("service error returns 500", func(t *testing.T) {
		svc := &mockDeliveryHistoryService{listByEndpointFn: func(int64, uuid.UUID, int) ([]DeliveryHistory, error) {
			return nil, errors.New("db down")
		}}
		w, env := get(svc, "/", true, epUUID.String())
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "Failed to retrieve delivery history", env.Error)
		assert.NotContains(t, w.Body.String(), "db down")
	})

	t.Run("success returns mapped rows scoped to the tenant", func(t *testing.T) {
		status := 200
		created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		row := DeliveryHistory{
			DeliveryHistoryID:   9, // internal id: never exposed
			DeliveryHistoryUUID: uuid.New(),
			EventID:             uuid.New(),
			EventType:           "user.created",
			AttemptCount:        2,
			FinalStatus:         "success",
			ResponseStatus:      &status,
			ResponseSummary:     "HTTP 200",
			ErrorReason:         "internal detail",
			IsReplay:            true,
			CreatedAt:           created,
		}
		var gotTenant int64
		var gotUUID uuid.UUID
		var gotLimit int
		svc := &mockDeliveryHistoryService{listByEndpointFn: func(tid int64, id uuid.UUID, limit int) ([]DeliveryHistory, error) {
			gotTenant, gotUUID, gotLimit = tid, id, limit
			return []DeliveryHistory{row}, nil
		}}

		w, env := get(svc, "/?limit=5", true, epUUID.String())

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
		assert.Equal(t, testTenantID, gotTenant)
		assert.Equal(t, epUUID, gotUUID)
		assert.Equal(t, 5, gotLimit)
		assert.True(t, env.Success)
		assert.Equal(t, "Delivery history retrieved successfully", env.Message)
		require.Len(t, env.Data, 1)
		assert.Equal(t, DeliveryHistoryResponseDTO{
			DeliveryHistoryUUID: row.DeliveryHistoryUUID,
			EventID:             row.EventID,
			EventType:           "user.created",
			AttemptCount:        2,
			FinalStatus:         "success",
			ResponseStatus:      &status,
			ResponseSummary:     "HTTP 200",
			IsReplay:            true,
			CreatedAt:           created,
		}, env.Data[0])
		assert.NotContains(t, w.Body.String(), "internal detail")
	})

	t.Run("default limit applies when none is given", func(t *testing.T) {
		var gotLimit int
		svc := &mockDeliveryHistoryService{listByEndpointFn: func(_ int64, _ uuid.UUID, limit int) ([]DeliveryHistory, error) {
			gotLimit = limit
			return nil, nil
		}}

		w, env := get(svc, "/", true, epUUID.String())

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, pagination.DefaultPageSize, gotLimit)
		assert.Empty(t, env.Data)
		assert.Contains(t, w.Body.String(), `"data":[]`, "an empty list, not null")
	})
}
