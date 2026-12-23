package auditlog

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// Backstop guarantees a management_audit_log row for every authenticated
// mutating request on the router it wraps (PLT-013). Handlers that audit
// themselves keep their detailed row; for any other non-GET request (SMTP/SMS
// config, webhooks, templates, branding, IP rules, event routes, signing keys
// and every route added later) it writes one floor row: who, which tenant,
// which route pattern, and the outcome from the status code. Requests that
// never resolved a principal (setup bootstrap, rejected tokens) are not logged.
func Backstop(logger ManagementAuditLogger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if logger == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			ctx, trail := middleware.WithAuditTrail(r.Context())
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r.WithContext(ctx))

			auth := trail.Auth()
			if trail.Written() || auth == nil || auth.User == nil || auth.Tenant == nil {
				return
			}
			route := r.URL.Path
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				route = rc.RoutePattern()
			}
			outcome := outcomeSuccess
			if sw.status >= http.StatusBadRequest {
				outcome = outcomeFailure
			}
			userID := auth.User.UserID
			tenantID := auth.Tenant.TenantID
			if target := trail.Target(); target != 0 {
				tenantID = target // a granted cross-tenant call (MTN-013)
			}
			_ = logger.Log(ctx, LogEntry{
				TenantID:      tenantID,
				ActorTenantID: auth.Tenant.TenantID,
				ActorUserID:   &userID,
				Action:        "http." + strings.ToLower(r.Method),
				ResourceType:  "route",
				ResourceID:    route,
				Changes:       fmt.Sprintf(`{"status":%d}`, sw.status),
				Outcome:       outcome,
			})
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }
