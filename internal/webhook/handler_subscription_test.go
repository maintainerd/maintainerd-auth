package webhook

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/stretchr/testify/assert"
)

func TestSubscriptionHandler_AddSubscription(t *testing.T) {
	t.Run("no tenant in context", func(t *testing.T) {
		h := newSubscriptionHandler(t, nil, nil, noopEventTypeRepo())
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/webhook-endpoints/any/subscriptions", nil)
		h.AddSubscription(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid endpoint UUID", func(t *testing.T) {
		h := newSubscriptionHandler(t, nil, nil, noopEventTypeRepo())
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/webhook-endpoints/bad-uuid/subscriptions", nil)
		r = withTenant(r)
		r = withChiParam(r, "webhook_endpoint_uuid", "not-a-uuid")
		h.AddSubscription(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("endpoint not found", func(t *testing.T) {
		repo := &mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(_ uuid.UUID, _ int64) (*WebhookEndpoint, error) {
				return nil, nil
			},
		}
		epUUID := uuid.New()
		etUUID := uuid.New()
		h := newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, repo, noopEventTypeRepo())
		w := httptest.NewRecorder()
		body := subscriptionRequestDTO{EventTypeUUID: etUUID.String()}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/webhook-endpoints/"+epUUID.String()+"/subscriptions", bytes.NewReader(raw))
		r = withTenant(r)
		r = withChiParam(r, "webhook_endpoint_uuid", epUUID.String())
		h.AddSubscription(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("event type not found", func(t *testing.T) {
		ep := &WebhookEndpoint{WebhookEndpointID: 1, WebhookEndpointUUID: uuid.New(), TenantID: 1}
		repo := &mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(_ uuid.UUID, _ int64) (*WebhookEndpoint, error) {
				return ep, nil
			},
		}
		etUUID := uuid.New()
		etRepo := &mockEventTypeRepo{
			findByUUIDFn: func(_ string) (*event.EventType, error) { return nil, nil },
		}
		h := newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, repo, etRepo)
		w := httptest.NewRecorder()
		body := subscriptionRequestDTO{EventTypeUUID: etUUID.String()}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/webhook-endpoints/"+ep.WebhookEndpointUUID.String()+"/subscriptions", bytes.NewReader(raw))
		r = withTenant(r)
		r = withChiParam(r, "webhook_endpoint_uuid", ep.WebhookEndpointUUID.String())
		h.AddSubscription(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("success", func(t *testing.T) {
		etUUID := uuid.New()
		ep := &WebhookEndpoint{WebhookEndpointID: 1, WebhookEndpointUUID: uuid.New(), TenantID: 1}
		repo := &mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(_ uuid.UUID, _ int64) (*WebhookEndpoint, error) {
				return ep, nil
			},
		}
		etRepo := &mockEventTypeRepo{
			findByUUIDFn: func(_ string) (*event.EventType, error) {
				return &event.EventType{EventTypeID: 5, EventTypeUUID: etUUID, Key: "user.created", TenantID: 1}, nil
			},
		}
		h := newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, repo, etRepo)
		w := httptest.NewRecorder()
		body := subscriptionRequestDTO{EventTypeUUID: etUUID.String()}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/webhook-endpoints/"+ep.WebhookEndpointUUID.String()+"/subscriptions", bytes.NewReader(raw))
		r = withTenant(r)
		r = withChiParam(r, "webhook_endpoint_uuid", ep.WebhookEndpointUUID.String())
		h.AddSubscription(w, r)
		assert.Equal(t, http.StatusCreated, w.Code)
	})
}

func TestSubscriptionHandler_RemoveSubscription(t *testing.T) {
	t.Run("no tenant", func(t *testing.T) {
		h := newSubscriptionHandler(t, nil, nil, noopEventTypeRepo())
		w := httptest.NewRecorder()
		r := httptest.NewRequest("DELETE", "/webhook-endpoints/any/subscriptions", nil)
		h.RemoveSubscription(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("endpoint not found", func(t *testing.T) {
		repo := &mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(_ uuid.UUID, _ int64) (*WebhookEndpoint, error) {
				return nil, nil
			},
		}
		epUUID := uuid.New()
		etUUID := uuid.New()
		h := newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, repo, noopEventTypeRepo())
		w := httptest.NewRecorder()
		body := subscriptionRequestDTO{EventTypeUUID: etUUID.String()}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("DELETE", "/webhook-endpoints/"+epUUID.String()+"/subscriptions", bytes.NewReader(raw))
		r = withTenant(r)
		r = withChiParam(r, "webhook_endpoint_uuid", epUUID.String())
		h.RemoveSubscription(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("event type not found", func(t *testing.T) {
		ep := &WebhookEndpoint{WebhookEndpointID: 1, WebhookEndpointUUID: uuid.New(), TenantID: 1}
		repo := &mockWebhookEndpointRepo{
			findByUUIDAndTenantFn: func(_ uuid.UUID, _ int64) (*WebhookEndpoint, error) {
				return ep, nil
			},
		}
		etUUID := uuid.New()
		etRepo := &mockEventTypeRepo{
			findByUUIDFn: func(_ string) (*event.EventType, error) { return nil, nil },
		}
		h := newSubscriptionHandler(t, &mockWebhookEndpointEventRepo{}, repo, etRepo)
		w := httptest.NewRecorder()
		body := subscriptionRequestDTO{EventTypeUUID: etUUID.String()}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("DELETE", "/webhook-endpoints/"+ep.WebhookEndpointUUID.String()+"/subscriptions", bytes.NewReader(raw))
		r = withTenant(r)
		r = withChiParam(r, "webhook_endpoint_uuid", ep.WebhookEndpointUUID.String())
		h.RemoveSubscription(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// M41 (TST-013): an endpoint of tenant 1 must not subscribe to, or unsubscribe
// from, an event type that belongs to tenant 2. The lookup is by UUID alone, so
// the handler's tenant comparison is the only boundary.
func TestSubscriptionHandler_ForeignTenantEventTypeIsNotFound(t *testing.T) {
	ep := &WebhookEndpoint{WebhookEndpointID: 1, WebhookEndpointUUID: uuid.New(), TenantID: testTenantID}
	epRepo := &mockWebhookEndpointRepo{
		findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) { return ep, nil },
	}
	etUUID := uuid.New()
	etRepo := &mockEventTypeRepo{findByUUIDFn: func(string) (*event.EventType, error) {
		return &event.EventType{EventTypeID: 9, EventTypeUUID: etUUID, Key: "user.created", TenantID: testTenantID + 1}, nil
	}}
	writes := 0
	links := &mockWebhookEndpointEventRepo{
		createFn:           func(e *WebhookEndpointEvent) (*WebhookEndpointEvent, error) { writes++; return e, nil },
		deleteByIdAndEvtFn: func(int64, int64) error { writes++; return nil },
	}
	h := newSubscriptionHandler(t, links, epRepo, etRepo)

	call := func(method string, fn http.HandlerFunc) int {
		raw, _ := json.Marshal(subscriptionRequestDTO{EventTypeUUID: etUUID.String()})
		r := httptest.NewRequest(method, "/webhook-endpoints/"+ep.WebhookEndpointUUID.String()+"/subscriptions", bytes.NewReader(raw))
		r = withChiParam(withTenant(r), "webhook_endpoint_uuid", ep.WebhookEndpointUUID.String())
		w := httptest.NewRecorder()
		fn(w, r)
		return w.Code
	}

	assert.Equal(t, http.StatusNotFound, call(http.MethodPost, h.AddSubscription))
	assert.Equal(t, http.StatusNotFound, call(http.MethodDelete, h.RemoveSubscription))
	assert.Zero(t, writes, "no subscription row may be written across tenants")
}
