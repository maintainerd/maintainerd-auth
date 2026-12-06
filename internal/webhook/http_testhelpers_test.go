package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const testTenantID int64 = 1

var (
	errNotFound      = apperror.NewNotFoundWithReason("not found")
	testTenantUUID   = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	testResourceUUID = uuid.MustParse("00000000-0000-0000-0000-000000000099")
)

type mockWebhookEndpointService struct {
	getAllFn       func(int64, []string, *string, int, int, string, string) (*WebhookEndpointServiceListResult, error)
	getByUUIDFn    func(int64, uuid.UUID) (*WebhookEndpointServiceDataResult, error)
	createFn       func(int64, string, bool, *int, *int, string, string) (*WebhookEndpointServiceDataResult, error)
	updateFn       func(int64, uuid.UUID, string, bool, bool, *int, *int, string, string) (*WebhookEndpointServiceDataResult, error)
	updateStatusFn func(int64, uuid.UUID, string) (*WebhookEndpointServiceDataResult, error)
	deleteFn       func(int64, uuid.UUID) (*WebhookEndpointServiceDataResult, error)
}

func (m *mockWebhookEndpointService) GetAll(_ context.Context, tid int64, status []string, url *string, page, limit int, sortBy, sortOrder string) (*WebhookEndpointServiceListResult, error) {
	if m.getAllFn != nil {
		return m.getAllFn(tid, status, url, page, limit, sortBy, sortOrder)
	}
	return &WebhookEndpointServiceListResult{}, nil
}

func (m *mockWebhookEndpointService) GetByUUID(_ context.Context, tid int64, id uuid.UUID) (*WebhookEndpointServiceDataResult, error) {
	if m.getByUUIDFn != nil {
		return m.getByUUIDFn(tid, id)
	}
	return nil, nil
}

func (m *mockWebhookEndpointService) Create(_ context.Context, tid int64, url string, subscribeAll bool, maxRetries, timeoutSeconds *int, description, status string) (*WebhookEndpointServiceDataResult, error) {
	if m.createFn != nil {
		return m.createFn(tid, url, subscribeAll, maxRetries, timeoutSeconds, description, status)
	}
	return nil, nil
}

func (m *mockWebhookEndpointService) Update(_ context.Context, tid int64, id uuid.UUID, url string, rotateSecret bool, subscribeAll bool, maxRetries, timeoutSeconds *int, description, status string) (*WebhookEndpointServiceDataResult, error) {
	if m.updateFn != nil {
		return m.updateFn(tid, id, url, rotateSecret, subscribeAll, maxRetries, timeoutSeconds, description, status)
	}
	return nil, nil
}

func (m *mockWebhookEndpointService) UpdateStatus(_ context.Context, tid int64, id uuid.UUID, status string) (*WebhookEndpointServiceDataResult, error) {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(tid, id, status)
	}
	return nil, nil
}

func (m *mockWebhookEndpointService) Delete(_ context.Context, tid int64, id uuid.UUID) (*WebhookEndpointServiceDataResult, error) {
	if m.deleteFn != nil {
		return m.deleteFn(tid, id)
	}
	return nil, nil
}

func withTenant(r *http.Request) *http.Request {
	tenant := &authctx.AuthTenant{TenantID: testTenantID, TenantUUID: testTenantUUID}
	return middleware.WithAuthContext(r, &authctx.AuthContext{Tenant: tenant})
}

func withChiParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		rctx = chi.NewRouteContext()
	}
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func badJSONReq(t *testing.T, method, target string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader("{bad json"))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func jsonReq(t *testing.T, method, url string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	r := httptest.NewRequest(method, url, &buf)
	r.Header.Set("Content-Type", "application/json")
	return r
}

// txDB is a database whose transactions begin and commit, for a service that
// runs its unit of work over mock repositories.
func txDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, mock := newWebhookEndpointMockGormDB(t)
	mock.MatchExpectationsInOrder(false)
	for range 8 {
		mock.ExpectBegin()
		mock.ExpectCommit()
	}
	return db
}

// newSubscriptionHandler builds the handler over the real service and the
// given mock stores, with a recorder nobody reads.
func newSubscriptionHandler(t *testing.T, subs WebhookEndpointEventRepository, eps WebhookEndpointRepository, ets eventTypeFinder) *SubscriptionHandler {
	t.Helper()
	svc := must(NewSubscriptionService(SubscriptionServiceDeps{DB: txDB(t), Endpoints: eps, Subscriptions: subs, EventTypes: ets, Audit: discardAudit()}))
	return NewSubscriptionHandler(svc)
}

// newReplayHandler builds the handler over the real service.
func newReplayHandler(eps WebhookEndpointRepository, replay ReplayFunc) *ReplayHandler {
	return NewReplayHandler(must(NewReplayService(ReplayServiceDeps{Endpoints: eps, Replay: replay, Audit: discardAudit()})))
}
