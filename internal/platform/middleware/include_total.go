package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

// IncludeTotalMiddleware honours ?include_total=false on every list endpoint
// (D2): the request context then tells the shared COUNT helper to skip its
// query, and the response leaves total and total_pages out. Absent means true.
// A value strconv.ParseBool rejects is a 400, not a silent default.
//
// It is also the one place every query string passes before a handler copies a
// filter into a WHERE clause (PLT-041): a NUL byte or invalid UTF-8 in any
// parameter answers 400, because Postgres rejects it (SQLSTATE 22021) and the
// handler would answer 500. The chain name stays, so the route snapshot holds.
func IncludeTotalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, bad := invalidQueryParam(r); bad {
			resp.Error(w, http.StatusBadRequest, "Validation failed", map[string]string{name: "must be valid UTF-8 without NUL bytes"})
			return
		}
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

// invalidQueryParam names the first query parameter whose key or value Postgres
// text cannot hold: invalid UTF-8 or a NUL byte.
func invalidQueryParam(r *http.Request) (string, bool) {
	if r.URL.RawQuery == "" {
		return "", false
	}
	for k, vs := range r.URL.Query() {
		if !validText(k) {
			return "query", true
		}
		for _, v := range vs {
			if !validText(v) {
				return k, true
			}
		}
	}
	return "", false
}

func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
