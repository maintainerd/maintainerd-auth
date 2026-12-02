package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	securityMiddleware "github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

type allowAllCORSResolver struct{}

func (allowAllCORSResolver) IsAllowedCORSOrigin(context.Context, string) bool { return true }

// TOK-017: client-registered origins are for the public token host. The internal
// control plane and the management port must not reflect them.
func TestPrivatePlanesDoNotReflectRegisteredOrigins(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	securityMiddleware.SetCORSOriginResolver(allowAllCORSResolver{})
	t.Cleanup(func() { securityMiddleware.SetCORSOriginResolver(nil) })

	application := &Application{}
	for name, router := range map[string]http.Handler{
		"internal":   buildInternalRouter(initHandlers(application), application),
		"management": buildManagementRouter(application),
	} {
		r := httptest.NewRequest(http.MethodOptions, "/health", nil)
		r.Header.Set("Origin", "https://app.thirdparty.example")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s plane reflected a registered origin: %q", name, got)
		}
	}
}
