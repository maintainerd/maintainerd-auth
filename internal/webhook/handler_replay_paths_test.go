package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type replayCall struct {
	ep       WebhookEndpoint
	eventID  uuid.UUID
	isReplay bool
}

type replayRecorder struct {
	calls []replayCall
	errs  map[int64]error
}

func (r *replayRecorder) fn(_ context.Context, ep WebhookEndpoint, eventID uuid.UUID, isReplay bool) error {
	r.calls = append(r.calls, replayCall{ep, eventID, isReplay})
	return r.errs[ep.WebhookEndpointID]
}

type replayEnvelope struct {
	Success bool           `json:"success"`
	Data    map[string]any `json:"data"`
	Message string         `json:"message"`
	Error   string         `json:"error"`
}

func doReplay(t *testing.T, h *ReplayHandler, body string) (*httptest.ResponseRecorder, replayEnvelope) {
	t.Helper()
	r := withTenant(httptest.NewRequest(http.MethodPost, "/webhook-replay", strings.NewReader(body)))
	w := httptest.NewRecorder()
	h.ReplayDelivery(w, r)
	var env replayEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return w, env
}

func TestReplayHandler_ReplayDelivery_Paths(t *testing.T) {
	eventID := uuid.New()
	epUUID := uuid.New()

	t.Run("unwired handler returns 503", func(t *testing.T) {
		var h *ReplayHandler
		w := httptest.NewRecorder()
		h.ReplayDelivery(w, withTenant(httptest.NewRequest(http.MethodPost, "/", nil)))
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Webhook replay is not available")
	})

	t.Run("malformed JSON returns 400", func(t *testing.T) {
		rec := &replayRecorder{}
		w, _ := doReplay(t, NewReplayHandler(nil, &mockWebhookEndpointRepo{}, rec.fn), "{bad")
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Empty(t, rec.calls)
	})

	t.Run("missing event_id returns 400", func(t *testing.T) {
		rec := &replayRecorder{}
		w, _ := doReplay(t, NewReplayHandler(nil, &mockWebhookEndpointRepo{}, rec.fn), `{}`)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "event_id is required")
		assert.Empty(t, rec.calls)
	})

	t.Run("invalid webhook_endpoint_id returns 400", func(t *testing.T) {
		rec := &replayRecorder{}
		body := `{"event_id":"` + eventID.String() + `","webhook_endpoint_id":"nope"}`
		w, _ := doReplay(t, NewReplayHandler(nil, &mockWebhookEndpointRepo{}, rec.fn), body)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "webhook_endpoint_id must be a UUID")
		assert.Empty(t, rec.calls)
	})

	single := `{"event_id":"` + eventID.String() + `","webhook_endpoint_id":"` + epUUID.String() + `"}`

	for name, lookup := range map[string]func(uuid.UUID, int64) (*WebhookEndpoint, error){
		"endpoint not in tenant returns 404": func(uuid.UUID, int64) (*WebhookEndpoint, error) { return nil, nil },
		"endpoint lookup error returns 404":  func(uuid.UUID, int64) (*WebhookEndpoint, error) { return nil, errors.New("db down") },
	} {
		t.Run(name, func(t *testing.T) {
			rec := &replayRecorder{}
			repo := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: lookup}
			w, env := doReplay(t, NewReplayHandler(nil, repo, rec.fn), single)
			assert.Equal(t, http.StatusNotFound, w.Code)
			assert.Equal(t, "Webhook endpoint not found", env.Error)
			assert.Empty(t, rec.calls, "nothing is replayed")
		})
	}

	t.Run("single endpoint replay error returns 500", func(t *testing.T) {
		rec := &replayRecorder{errs: map[int64]error{3: errors.New("boom")}}
		repo := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(uuid.UUID, int64) (*WebhookEndpoint, error) {
			return &WebhookEndpoint{WebhookEndpointID: 3}, nil
		}}
		w, env := doReplay(t, NewReplayHandler(nil, repo, rec.fn), single)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "Replay failed", env.Error)
		assert.NotContains(t, w.Body.String(), "boom")
	})

	t.Run("single endpoint replay succeeds", func(t *testing.T) {
		rec := &replayRecorder{}
		var gotUUID uuid.UUID
		var gotTenant int64
		repo := &mockWebhookEndpointRepo{findByUUIDAndTenantFn: func(id uuid.UUID, tid int64) (*WebhookEndpoint, error) {
			gotUUID, gotTenant = id, tid
			return &WebhookEndpoint{WebhookEndpointID: 3, WebhookEndpointUUID: id}, nil
		}}
		w, env := doReplay(t, NewReplayHandler(nil, repo, rec.fn), single)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "Replay initiated", env.Message)
		assert.Equal(t, epUUID, gotUUID)
		assert.Equal(t, testTenantID, gotTenant)
		require.Len(t, rec.calls, 1)
		assert.Equal(t, int64(3), rec.calls[0].ep.WebhookEndpointID)
		assert.Equal(t, eventID, rec.calls[0].eventID)
		assert.True(t, rec.calls[0].isReplay)
	})

	all := `{"event_id":"` + eventID.String() + `"}`

	t.Run("listing tenant endpoints fails returns 500", func(t *testing.T) {
		rec := &replayRecorder{}
		repo := &mockWebhookEndpointRepo{findActiveByTenantIDFn: func(int64) ([]WebhookEndpoint, error) {
			return nil, errors.New("db down")
		}}
		w, env := doReplay(t, NewReplayHandler(nil, repo, rec.fn), all)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, "Failed to find endpoints", env.Error)
		assert.Empty(t, rec.calls)
	})

	t.Run("replay to all counts successes and continues past failures", func(t *testing.T) {
		rec := &replayRecorder{errs: map[int64]error{2: errors.New("boom")}}
		var gotTenant int64
		repo := &mockWebhookEndpointRepo{findActiveByTenantIDFn: func(tid int64) ([]WebhookEndpoint, error) {
			gotTenant = tid
			return []WebhookEndpoint{{WebhookEndpointID: 1}, {WebhookEndpointID: 2}, {WebhookEndpointID: 3}}, nil
		}}
		w, env := doReplay(t, NewReplayHandler(nil, repo, rec.fn), all)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, testTenantID, gotTenant)
		assert.Equal(t, "Replay completed", env.Message)
		assert.Equal(t, map[string]any{"replayed": float64(2), "total": float64(3), "event_id": eventID.String()}, env.Data)
		require.Len(t, rec.calls, 3, "a failing endpoint does not stop the rest")
		for _, c := range rec.calls {
			assert.Equal(t, eventID, c.eventID)
			assert.True(t, c.isReplay)
		}
	})
}

func TestRateLimitAndCapMiddleware_Paths(t *testing.T) {
	t.Run("unwired repo passes through", func(t *testing.T) {
		called := false
		h := RateLimitAndCapMiddleware(nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
		h.ServeHTTP(httptest.NewRecorder(), withTenant(httptest.NewRequest(http.MethodPost, "/", nil)))
		assert.True(t, called)
	})

	t.Run("no tenant passes through without counting", func(t *testing.T) {
		counted := false
		repo := &mockWebhookEndpointRepo{countByTenantIDFn: func(int64) (int64, error) { counted = true; return 0, nil }}
		called := false
		h := RateLimitAndCapMiddleware(repo)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
		assert.True(t, called)
		assert.False(t, counted)
	})

	t.Run("count error fails closed with 503", func(t *testing.T) {
		var gotTenant int64
		repo := &mockWebhookEndpointRepo{countByTenantIDFn: func(tid int64) (int64, error) {
			gotTenant = tid
			return 0, errors.New("db down")
		}}
		called := false
		h := RateLimitAndCapMiddleware(repo)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, withTenant(httptest.NewRequest(http.MethodPost, "/", nil)))
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
		assert.Contains(t, w.Body.String(), "Unable to verify webhook endpoint quota")
		assert.False(t, called)
		assert.Equal(t, testTenantID, gotTenant)
	})

	t.Run("one below the cap passes through", func(t *testing.T) {
		repo := &mockWebhookEndpointRepo{countByTenantIDFn: func(int64) (int64, error) { return maxEndpointsPerTenant - 1, nil }}
		called := false
		h := RateLimitAndCapMiddleware(repo)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusCreated)
		}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, withTenant(httptest.NewRequest(http.MethodPost, "/", nil)))
		assert.True(t, called)
		assert.Equal(t, http.StatusCreated, w.Code)
	})
}
