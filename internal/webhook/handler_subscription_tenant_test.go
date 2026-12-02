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
	h := NewSubscriptionHandler(links, epRepo, etRepo)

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
