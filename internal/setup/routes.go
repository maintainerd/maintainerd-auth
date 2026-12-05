package setup

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// SetupRoute mounts the first-run wizard. mutationLimit throttles the mutating
// calls per client, so the setup token cannot be guessed at line rate (the gRPC
// bootstrap path has the same per-peer limit).
func SetupRoute(r chi.Router, setupHandler *SetupHandler, mutationLimit func(http.Handler) http.Handler) {
	// Apply stricter limits for setup endpoints (inherits global security middleware)
	r.Group(func(r chi.Router) {
		// Stricter request size limit for setup endpoints (1MB vs 10MB global)
		r.Use(middleware.RequestSizeLimitMiddleware(1024 * 1024))

		// Stricter timeout for setup operations (30s vs 60s global)
		r.Use(middleware.TimeoutMiddleware(30 * time.Second))

		// Setup status endpoint (always available)
		r.Get("/setup/status", setupHandler.GetSetupStatus)

		r.Group(func(r chi.Router) {
			r.Use(mutationLimit)

			// Explicitly locks setup once bootstrap records are provisioned.
			r.Post("/setup/complete", setupHandler.CompleteSetup)

			// Optional controller registration before setup is locked.
			r.Post("/setup/register-control-service", setupHandler.RegisterControlService)

			// Tenant setup (one-time only)
			r.Post("/setup/create_tenant", setupHandler.CreateTenant)

			// Admin setup (one-time only, requires tenant to exist)
			r.Post("/setup/create_admin", setupHandler.CreateAdmin)
		})
	})
}
