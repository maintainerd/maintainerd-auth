package auditlog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

type recordingAuditLogger struct{ entries []LogEntry }

func (l *recordingAuditLogger) Log(ctx context.Context, e LogEntry) error {
	l.entries = append(l.entries, e)
	middleware.AuditTrailFromContext(ctx).MarkWritten()
	return nil
}

// PLT-013: a mutating request whose handler writes no audit row (SMTP config,
// webhooks, templates, IP rules, signing keys...) still gets exactly one floor
// row; a handler that audits itself is not duplicated; reads are not logged.
func TestBackstop(t *testing.T) {
	auth := &authctx.AuthContext{User: &authctx.AuthUser{UserID: 9}, Tenant: &authctx.AuthTenant{TenantID: 4}}
	authenticate := func(next http.Handler) http.Handler { // stands in for UserContextMiddleware
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			middleware.AuditTrailFromContext(r.Context()).SetAuth(auth)
			next.ServeHTTP(w, r)
		})
	}
	logger := &recordingAuditLogger{}
	r := chi.NewRouter()
	r.Use(Backstop(logger))
	r.With(authenticate).Put("/email-config", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.With(authenticate).Delete("/webhooks/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	r.With(authenticate).Post("/roles", func(w http.ResponseWriter, req *http.Request) {
		_ = logger.Log(req.Context(), LogEntry{Action: "role.create"})
		w.WriteHeader(http.StatusCreated)
	})
	r.With(authenticate).Get("/roles", func(w http.ResponseWriter, _ *http.Request) {})
	r.Post("/setup/tenant", func(w http.ResponseWriter, _ *http.Request) {}) // no principal

	for _, c := range []struct{ method, path string }{
		{http.MethodPut, "/email-config"}, {http.MethodDelete, "/webhooks/abc"},
		{http.MethodPost, "/roles"}, {http.MethodGet, "/roles"}, {http.MethodPost, "/setup/tenant"},
	} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, nil))
	}

	require.Len(t, logger.entries, 3)
	assert.Equal(t, LogEntry{TenantID: 4, ActorTenantID: 4, ActorUserID: ptrInt64(9), Action: "http.put", ResourceType: "route",
		ResourceID: "/email-config", Changes: `{"status":200}`, Outcome: "success"}, logger.entries[0])
	assert.Equal(t, "/webhooks/{id}", logger.entries[1].ResourceID)
	assert.Equal(t, "failure", logger.entries[1].Outcome)
	assert.Equal(t, "role.create", logger.entries[2].Action, "a self-audited handler gets no extra row")
}

// MTN-013: a granted cross-tenant call is logged in the target tenant, with
// the caller's own tenant as the actor's tenant.
func TestBackstop_CrossTenantTarget(t *testing.T) {
	auth := &authctx.AuthContext{User: &authctx.AuthUser{UserID: 9}, Tenant: &authctx.AuthTenant{TenantID: 1}}
	logger := &recordingAuditLogger{}
	r := chi.NewRouter()
	r.Use(Backstop(logger))
	r.Put("/x", func(w http.ResponseWriter, req *http.Request) {
		trail := middleware.AuditTrailFromContext(req.Context())
		trail.SetAuth(auth)
		trail.SetTarget(7)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/x", nil))
	require.Len(t, logger.entries, 1)
	assert.Equal(t, int64(7), logger.entries[0].TenantID)
	assert.Equal(t, int64(1), logger.entries[0].ActorTenantID)
}

func ptrInt64(v int64) *int64 { return &v }
