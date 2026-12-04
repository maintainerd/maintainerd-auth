package webhook

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
)

// TestWebhookEndpointHandler_PassesTheCallersTenant (TST-013 case 7): every
// endpoint handler hands the service the tenant of the auth context, never a
// constant or a tenant from the request. The tenant is deliberately not
// testTenantID so a hardcoded fixture value cannot pass.
func TestWebhookEndpointHandler_PassesTheCallersTenant(t *testing.T) {
	const callerTenant int64 = 7331
	var got []int64
	spy := func(tid int64) { got = append(got, tid) }
	svc := &mockWebhookEndpointService{
		getAllFn: func(tid int64, _ []string, _ *string, _, _ int, _, _ string) (*WebhookEndpointServiceListResult, error) {
			spy(tid)
			return &WebhookEndpointServiceListResult{}, nil
		},
		getByUUIDFn: func(tid int64, _ uuid.UUID) (*WebhookEndpointServiceDataResult, error) {
			spy(tid)
			return webhookResult(), nil
		},
		createFn: func(tid int64, _ string, _ bool, _, _ *int, _, _ string) (*WebhookEndpointServiceDataResult, error) {
			spy(tid)
			return webhookResult(), nil
		},
		updateFn: func(tid int64, _ uuid.UUID, _ string, _, _ bool, _, _ *int, _, _ string) (*WebhookEndpointServiceDataResult, error) {
			spy(tid)
			return webhookResult(), nil
		},
		updateStatusFn: func(tid int64, _ uuid.UUID, _ string) (*WebhookEndpointServiceDataResult, error) {
			spy(tid)
			return webhookResult(), nil
		},
		deleteFn: func(tid int64, _ uuid.UUID) (*WebhookEndpointServiceDataResult, error) {
			spy(tid)
			return webhookResult(), nil
		},
	}
	h := NewWebhookEndpointHandler(svc)
	asCaller := func(r *http.Request) *http.Request {
		r = withChiParam(r, "webhook_endpoint_uuid", testResourceUUID.String())
		return middleware.WithAuthContext(r, &authctx.AuthContext{Tenant: &authctx.AuthTenant{TenantID: callerTenant, TenantUUID: uuid.New()}})
	}
	hook := map[string]any{"url": "https://example.com/hook", "subscribe_all": true}
	calls := []struct {
		name string
		run  func(w http.ResponseWriter)
	}{
		{"GetAll", func(w http.ResponseWriter) {
			h.GetAll(w, asCaller(httptest.NewRequest(http.MethodGet, "/webhook-endpoints", nil)))
		}},
		{"Get", func(w http.ResponseWriter) { h.Get(w, asCaller(httptest.NewRequest(http.MethodGet, "/x", nil))) }},
		{"Create", func(w http.ResponseWriter) { h.Create(w, asCaller(jsonReq(t, http.MethodPost, "/x", hook))) }},
		{"Update", func(w http.ResponseWriter) { h.Update(w, asCaller(jsonReq(t, http.MethodPut, "/x", hook))) }},
		{"UpdateStatus", func(w http.ResponseWriter) {
			h.UpdateStatus(w, asCaller(jsonReq(t, http.MethodPatch, "/x", map[string]any{"status": "active"})))
		}},
		{"Delete", func(w http.ResponseWriter) { h.Delete(w, asCaller(httptest.NewRequest(http.MethodDelete, "/x", nil))) }},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			got = nil
			w := httptest.NewRecorder()
			c.run(w)
			assert.Less(t, w.Code, 300, w.Body.String())
			assert.Equal(t, []int64{callerTenant}, got, "the service must receive the auth-context tenant exactly once")
		})
	}
}
