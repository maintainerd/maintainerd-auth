package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestReplayHandler_ReplayDelivery(t *testing.T) {
	t.Run("no tenant", func(t *testing.T) {
		h := NewReplayHandler(nil, nil, nil)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/webhook-replay", nil)
		h.ReplayDelivery(w, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("invalid event_id", func(t *testing.T) {
		h := NewReplayHandler(nil, nil, nil)
		w := httptest.NewRecorder()
		body := replayRequestDTO{EventID: "bad"}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/webhook-replay", bytes.NewReader(raw))
		r = withTenant(r)
		h.ReplayDelivery(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("replay to all endpoints", func(t *testing.T) {
		repo := &mockWebhookEndpointRepo{
			findActiveByTenantIDFn: func(_ int64) ([]WebhookEndpoint, error) {
				return []WebhookEndpoint{}, nil
			},
		}
		h := NewReplayHandler(nil, repo, func(ctx context.Context, ep WebhookEndpoint, eventID uuid.UUID, isReplay bool) error {
			return nil
		})
		w := httptest.NewRecorder()
		body := replayRequestDTO{EventID: uuid.New().String()}
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/webhook-replay", bytes.NewReader(raw))
		r = withTenant(r)
		h.ReplayDelivery(w, r)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestRateLimitAndCapMiddleware(t *testing.T) {
	t.Run("no tenant passes through", func(t *testing.T) {
		mw := RateLimitAndCapMiddleware(nil)
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil))
		assert.True(t, called)
	})

	t.Run("under limit passes through", func(t *testing.T) {
		repo := &mockWebhookEndpointRepo{
			countByTenantIDFn: func(_ int64) (int64, error) {
				return 10, nil
			},
		}
		mw := RateLimitAndCapMiddleware(repo)
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))
		r := httptest.NewRequest("POST", "/", nil)
		r = withTenant(r)
		handler.ServeHTTP(httptest.NewRecorder(), r)
		assert.True(t, called)
	})

	t.Run("at capacity returns 429", func(t *testing.T) {
		repo := &mockWebhookEndpointRepo{
			countByTenantIDFn: func(_ int64) (int64, error) {
				return 50, nil
			},
		}
		mw := RateLimitAndCapMiddleware(repo)
		called := false
		handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))
		r := httptest.NewRequest("POST", "/", nil)
		r = withTenant(r)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		assert.False(t, called)
		assert.Equal(t, http.StatusTooManyRequests, w.Code)
	})
}
