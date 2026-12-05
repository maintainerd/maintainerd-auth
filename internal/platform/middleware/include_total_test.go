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
