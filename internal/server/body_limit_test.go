package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Every plane caps the request body, so a handler may parse a form without a
// limit of its own. The gosec G120 scoping rule in .golangci.yml rests on this.
func TestEveryPlaneCapsTheRequestBody(t *testing.T) {
	application := &Application{}
	h := initHandlers(application)
	for name, router := range map[string]http.Handler{
		"internal":   buildInternalRouter(h, application),
		"management": buildManagementRouter(application),
		"public":     buildPublicRouter(h, application),
	} {
		t.Run(name, func(t *testing.T) {
			mux, ok := router.(*chi.Mux)
			if !ok {
				t.Fatalf("router type = %T", router)
			}
			var read int64
			var readErr error
			reached := false
			chain := mux.Middlewares().HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				reached = true
				read, readErr = io.Copy(io.Discard, r.Body)
			})
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`"`+strings.Repeat("a", 2<<20)+`"`))
			req.Header.Set("Content-Type", "application/json")
			chain.ServeHTTP(httptest.NewRecorder(), req)
			if !reached {
				t.Fatal("the request never reached the handler")
			}
			if readErr == nil || read > 1<<20 {
				t.Fatalf("read %d bytes (error %v), want the 1 MiB cap to stop it", read, readErr)
			}
		})
	}
}
