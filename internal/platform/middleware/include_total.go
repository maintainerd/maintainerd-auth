package middleware

import (
	"net/http"
	"strconv"

	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

// IncludeTotalMiddleware honours ?include_total=false on every list endpoint
// (D2): the request context then tells the shared COUNT helper to skip its
// query, and the response leaves total and total_pages out. Absent means true.
// A value strconv.ParseBool rejects is a 400, not a silent default.
func IncludeTotalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, present := r.URL.Query()["include_total"]
		if !present {
			next.ServeHTTP(w, r)
			return
		}
		include, err := strconv.ParseBool(raw[0])
		if err != nil || len(raw) > 1 {
			resp.Error(w, http.StatusBadRequest, "include_total must be true or false")
			return
		}
		if !include {
			r = r.WithContext(pagination.WithoutTotal(r.Context()))
		}
		next.ServeHTTP(w, r)
	})
}
