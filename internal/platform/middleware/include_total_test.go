package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
)

func TestIncludeTotalMiddleware(t *testing.T) {
	cases := []struct {
		query   string
		status  int
		include bool
	}{
		{"", http.StatusOK, true},
		{"?include_total=true", http.StatusOK, true},
		{"?include_total=1", http.StatusOK, true},
		{"?include_total=false", http.StatusOK, false},
		{"?include_total=0", http.StatusOK, false},
		{"?include_total=FALSE&page=2", http.StatusOK, false},
		{"?include_total=nope", http.StatusBadRequest, true},
		{"?include_total=", http.StatusBadRequest, true},
		{"?include_total=false&include_total=true", http.StatusBadRequest, true},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			include := true
			h := IncludeTotalMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				include = pagination.IncludeTotal(r.Context())
			}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/users"+tc.query, nil))
			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.include, include)
			if tc.status == http.StatusBadRequest {
				assert.Contains(t, w.Body.String(), "include_total must be true or false")
			}
		})
	}
}

func TestIncludeTotalMiddleware_RejectsInvalidText(t *testing.T) {
	cases := []struct {
		name, query string
		status      int
	}{
		{"clean", "?name=a%20b&page=2", http.StatusOK},
		{"unicode", "?name=%E2%9C%93", http.StatusOK},
		{"no query", "", http.StatusOK},
		{"nul in value", "?name=a%00b", http.StatusBadRequest},
		{"nul in second value", "?name=ok&name=a%00b", http.StatusBadRequest},
		{"invalid utf-8", "?event_type=%ff%fe", http.StatusBadRequest},
		{"nul in key", "?na%00me=x", http.StatusBadRequest},
		{"zap attack string", "?status=%27%22%00%3CscrIpt%3Ealert(1)%3B%3C%2FscRipt%3E", http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := IncludeTotalMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/roles"+tc.query, nil))
			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.status == http.StatusOK, called)
			if tc.status == http.StatusBadRequest {
				assert.Contains(t, w.Body.String(), "Validation failed")
			}
		})
	}
}
