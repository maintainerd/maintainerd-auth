package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tokenRequest(ip string, form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/token", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = ip + ":4000"
	return r
}

func statusHandler(status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.WriteHeader(status)
	})
}

func TestOAuthTokenRateLimit(t *testing.T) {
	codeGrant := url.Values{"grant_type": {"authorization_code"}, "client_id": {"backend"}}

	t.Run("successful exchanges from one IP are not held to the login limit", func(t *testing.T) {
		mw := OAuthTokenRateLimitMiddleware(newTestRedisClient(t), 10, 600, time.Minute)(statusHandler(http.StatusOK))
		for i := 0; i < 100; i++ {
			w := httptest.NewRecorder()
			mw.ServeHTTP(w, tokenRequest("10.1.1.1", codeGrant))
			require.Equal(t, http.StatusOK, w.Code, "request %d", i+1)
		}
	})

	t.Run("device polling is never limited", func(t *testing.T) {
		poll := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "client_id": {"cli"}}
		mw := OAuthTokenRateLimitMiddleware(newTestRedisClient(t), 10, 600, time.Minute)(statusHandler(http.StatusBadRequest))
		for i := 0; i < 20; i++ {
			w := httptest.NewRecorder()
			mw.ServeHTTP(w, tokenRequest("10.1.1.2", poll))
			require.Equal(t, http.StatusBadRequest, w.Code, "poll %d", i+1)
		}
	})

	t.Run("failed client auth from one IP is throttled with an OAuth 429", func(t *testing.T) {
		mw := OAuthTokenRateLimitMiddleware(newTestRedisClient(t), 3, 600, time.Minute)(statusHandler(http.StatusUnauthorized))
		for i := 0; i < 3; i++ {
			w := httptest.NewRecorder()
			mw.ServeHTTP(w, tokenRequest("10.1.1.3", codeGrant))
			require.Equal(t, http.StatusUnauthorized, w.Code)
		}
		w := httptest.NewRecorder()
		mw.ServeHTTP(w, tokenRequest("10.1.1.3", codeGrant))
		require.Equal(t, http.StatusTooManyRequests, w.Code)
		assert.NotEmpty(t, w.Header().Get("Retry-After"))
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "temporarily_unavailable", body["error"])

		// another IP is unaffected
		w = httptest.NewRecorder()
		mw.ServeHTTP(w, tokenRequest("10.1.1.4", codeGrant))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("per-client limit counts only successes", func(t *testing.T) {
		rdb := newTestRedisClient(t)
		ok := OAuthTokenRateLimitMiddleware(rdb, 1000, 2, time.Minute)(statusHandler(http.StatusOK))
		for i := 0; i < 2; i++ {
			w := httptest.NewRecorder()
			ok.ServeHTTP(w, tokenRequest("10.1.1.5", codeGrant))
			require.Equal(t, http.StatusOK, w.Code)
		}
		w := httptest.NewRecorder()
		ok.ServeHTTP(w, tokenRequest("10.1.1.6", codeGrant))
		assert.Equal(t, http.StatusTooManyRequests, w.Code)
		assert.NotEmpty(t, w.Header().Get("Retry-After"))

		// failures sent under another client's id never charge its bucket
		failing := OAuthTokenRateLimitMiddleware(rdb, 1000, 2, time.Minute)(statusHandler(http.StatusUnauthorized))
		victim := url.Values{"grant_type": {"authorization_code"}, "client_id": {"victim"}}
		for i := 0; i < 5; i++ {
			failing.ServeHTTP(httptest.NewRecorder(), tokenRequest("10.1.1.7", victim))
		}
		w = httptest.NewRecorder()
		ok.ServeHTTP(w, tokenRequest("10.1.1.8", victim))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("introspection has its own per-client bucket (TOK-007)", func(t *testing.T) {
		rdb := newTestRedisClient(t)
		mw := OAuthTokenRateLimitMiddleware(rdb, 1000, 2, time.Minute)(statusHandler(http.StatusOK))
		rs := url.Values{"token": {"t"}, "client_id": {"billing-api"}}
		introspect := func() int {
			r := tokenRequest("10.1.2.1", rs)
			r.URL.Path = "/api/v1/oauth/introspect"
			w := httptest.NewRecorder()
			mw.ServeHTTP(w, r)
			return w.Code
		}
		for i := 0; i < 2; i++ {
			require.Equal(t, http.StatusOK, introspect())
		}
		assert.Equal(t, http.StatusTooManyRequests, introspect())

		// the client's token budget is untouched
		w := httptest.NewRecorder()
		mw.ServeHTTP(w, tokenRequest("10.1.2.1", rs))
		assert.Equal(t, http.StatusOK, w.Code)
	})
}
