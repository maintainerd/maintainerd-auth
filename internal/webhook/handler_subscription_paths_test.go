package webhook

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type subscriptionEnvelope struct {
	Success bool              `json:"success"`
	Data    []subscriptionDTO `json:"data"`
	Message string            `json:"message"`
	Error   string            `json:"error"`
}

func subReq(method, epParam, body string) *http.Request {
	r := withTenant(httptest.NewRequest(method, "/webhook-endpoints/x/subscriptions", strings.NewReader(body)))
	return withChiParam(r, "webhook_endpoint_uuid", epParam)
}

func foundEndpointRepo(ep *WebhookEndpoint) *mockWebhookEndpointRepo {
	return &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return ep, nil }}
}

func TestSubscriptionHandler_ListSubscriptions(t *testing.T) {
	ep := &WebhookEndpoint{WebhookEndpointID: 4, WebhookEndpointUUID: uuid.New(), TenantID: testTenantID}

	t.Run("no tenant returns 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, nil, nil, noopEventTypeRepo()).ListSubscriptions(w, httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid endpoint UUID returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, nil, nil, noopEventTypeRepo()).ListSubscriptions(w, subReq(http.MethodGet, "bad", ""))
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "Invalid webhook endpoint UUID")
	})

	for name, lookup := range map[string]func(uuid.UUID, int64) (*WebhookEndpoint, error){
		"endpoint not in tenant returns 404": func(uuid.UUID, int64) (*WebhookEndpoint, error) { return nil, nil },
		"endpoint lookup error returns 404":  func(uuid.UUID, int64) (*WebhookEndpoint, error) { return nil, errors.New("db down") },
	} {
		t.Run(name, func(t *testing.T) {
			listed := false
			links := &mockWebhookEndpointEventRepo{findByEndpointIDFn: func(int64) ([]WebhookEndpointEvent, error) {
				listed = true
				return nil, nil
			}}
			w := httptest.NewRecorder()
			newSubscriptionHandler(t, links, &mockWebhookEndpointRepo{findByUUIDAndTenantFn: lookup}, noopEventTypeRepo()).
				ListSubscriptions(w, subReq(http.MethodGet, uuid.NewString(), ""))
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.False(t, listed)
		})
	}

	t.Run("subscription list error returns 500", func(t *testing.T) {
		links := &mockWebhookEndpointEventRepo{findByEndpointIDFn: func(int64) ([]WebhookEndpointEvent, error) {
			return nil, errors.New("db down")
		}}
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, links, foundEndpointRepo(ep), noopEventTypeRepo()).
			ListSubscriptions(w, subReq(http.MethodGet, ep.WebhookEndpointUUID.String(), ""))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Contains(t, w.Body.String(), "Failed to list subscriptions")
	})

	t.Run("success maps event types and skips missing ones", func(t *testing.T) {
		etUUID := uuid.New()
		var gotEndpoint int64
		var gotUUID uuid.UUID
		var gotTenant int64
		epRepo := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(id uuid.UUID, tid int64) (*WebhookEndpoint, error) {
			gotUUID, gotTenant = id, tid
			return ep, nil
		}}
		links := &mockWebhookEndpointEventRepo{findByEndpointIDFn: func(id int64) ([]WebhookEndpointEvent, error) {
			gotEndpoint = id
			return []WebhookEndpointEvent{{EventTypeID: 5}, {EventTypeID: 6}}, nil
		}}
		var looked []any
		etRepo := &mockEventTypeRepo{findByIDFn: func(id any) (*event.EventType, error) {
			looked = append(looked, id)
			if id == int64(5) {
				return &event.EventType{EventTypeID: 5, EventTypeUUID: etUUID, Key: "user.created"}, nil
			}
			return nil, nil // deleted event type
		}}
		w := httptest.NewRecorder()

		newSubscriptionHandler(t, links, epRepo, etRepo).ListSubscriptions(w, subReq(http.MethodGet, ep.WebhookEndpointUUID.String(), ""))

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, ep.WebhookEndpointUUID, gotUUID)
		assert.Equal(t, testTenantID, gotTenant)
		assert.Equal(t, int64(4), gotEndpoint)
		assert.Equal(t, []any{int64(5), int64(6)}, looked)
		var env subscriptionEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		assert.Equal(t, "Subscriptions retrieved successfully", env.Message)
		assert.Equal(t, []subscriptionDTO{{EventTypeUUID: etUUID.String(), EventTypeKey: "user.created"}}, env.Data)
	})
}

func TestSubscriptionHandler_BodyAndWritePaths(t *testing.T) {
	ep := &WebhookEndpoint{WebhookEndpointID: 4, WebhookEndpointUUID: uuid.New(), TenantID: testTenantID}
	etUUID := uuid.New()
	et := &event.EventType{EventTypeID: 5, EventTypeUUID: etUUID, Key: "user.created", TenantID: testTenantID}
	validBody := `{"event_type_id":"` + etUUID.String() + `"}`

	type handlerFn func(*SubscriptionHandler) http.HandlerFunc
	handlers := map[string]struct {
		method string
		fn     handlerFn
	}{
		"AddSubscription":    {http.MethodPost, func(h *SubscriptionHandler) http.HandlerFunc { return h.AddSubscription }},
		"RemoveSubscription": {http.MethodDelete, func(h *SubscriptionHandler) http.HandlerFunc { return h.RemoveSubscription }},
	}
	for name, hc := range handlers {
		t.Run(name+" invalid endpoint UUID returns 400", func(t *testing.T) {
			w := httptest.NewRecorder()
			hc.fn(newSubscriptionHandler(t, nil, nil, noopEventTypeRepo()))(w, subReq(hc.method, "bad", validBody))
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
		t.Run(name+" malformed JSON returns 400", func(t *testing.T) {
			w := httptest.NewRecorder()
			hc.fn(newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, foundEndpointRepo(ep), noopEventTypeRepo()))(w, subReq(hc.method, ep.WebhookEndpointUUID.String(), "{bad"))
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
		t.Run(name+" invalid event_type_id returns 400", func(t *testing.T) {
			looked := false
			etRepo := &mockEventTypeRepo{findByUUIDFn: func(string) (*event.EventType, error) { looked = true; return et, nil }}
			w := httptest.NewRecorder()
			hc.fn(newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, foundEndpointRepo(ep), etRepo))(w, subReq(hc.method, ep.WebhookEndpointUUID.String(), `{"event_type_id":"nope"}`))
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), "event_type_id must be a UUID")
			assert.False(t, looked)
		})
		t.Run(name+" event type lookup error returns 404", func(t *testing.T) {
			etRepo := &mockEventTypeRepo{findByUUIDFn: func(string) (*event.EventType, error) { return nil, errors.New("db down") }}
			w := httptest.NewRecorder()
			hc.fn(newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, foundEndpointRepo(ep), etRepo))(w, subReq(hc.method, ep.WebhookEndpointUUID.String(), validBody))
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.Contains(t, w.Body.String(), "Event type not found")
		})
	}

	etRepo := &mockEventTypeRepo{findByUUIDFn: func(id string) (*event.EventType, error) {
		if id != etUUID.String() {
			return nil, nil
		}
		return et, nil
	}}

	t.Run("AddSubscription create error returns 500", func(t *testing.T) {
		links := &mockWebhookEndpointEventRepo{createFn: func(*WebhookEndpointEvent) (*WebhookEndpointEvent, error) {
			return nil, errors.New("db down")
		}}
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, links, foundEndpointRepo(ep), etRepo).AddSubscription(w, subReq(http.MethodPost, ep.WebhookEndpointUUID.String(), validBody))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Contains(t, w.Body.String(), "Failed to add subscription")
	})

	t.Run("AddSubscription success writes the link and returns 201", func(t *testing.T) {
		var got *WebhookEndpointEvent
		links := &mockWebhookEndpointEventRepo{createFn: func(e *WebhookEndpointEvent) (*WebhookEndpointEvent, error) {
			got = e
			return e, nil
		}}
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, links, foundEndpointRepo(ep), etRepo).AddSubscription(w, subReq(http.MethodPost, ep.WebhookEndpointUUID.String(), validBody))
		assert.Equal(t, http.StatusCreated, w.Code)
		require.NotNil(t, got)
		assert.Equal(t, int64(4), got.WebhookEndpointID)
		assert.Equal(t, int64(5), got.EventTypeID)
		var env struct {
			Data subscriptionDTO `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		assert.Equal(t, subscriptionDTO{EventTypeUUID: etUUID.String(), EventTypeKey: "user.created"}, env.Data)
	})

	t.Run("RemoveSubscription delete error returns 500", func(t *testing.T) {
		links := &mockWebhookEndpointEventRepo{deleteByIdAndEvtFn: func(int64, int64) error { return errors.New("db down") }}
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, links, foundEndpointRepo(ep), etRepo).RemoveSubscription(w, subReq(http.MethodDelete, ep.WebhookEndpointUUID.String(), validBody))
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Contains(t, w.Body.String(), "Failed to remove subscription")
	})

	t.Run("RemoveSubscription success deletes the link and returns 200", func(t *testing.T) {
		var gotEP, gotET int64
		links := &mockWebhookEndpointEventRepo{deleteByIdAndEvtFn: func(epID, etID int64) error {
			gotEP, gotET = epID, etID
			return nil
		}}
		w := httptest.NewRecorder()
		newSubscriptionHandler(t, links, foundEndpointRepo(ep), etRepo).RemoveSubscription(w, subReq(http.MethodDelete, ep.WebhookEndpointUUID.String(), validBody))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "Subscription removed")
		assert.Equal(t, int64(4), gotEP)
		assert.Equal(t, int64(5), gotET)
	})
}
