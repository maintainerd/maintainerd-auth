package webhook

import (
	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// WebhookEndpointRoute registers webhook endpoint management routes.
func WebhookEndpointRoute(
	r chi.Router,
	webhookEndpointHandler *WebhookEndpointHandler,
	replayHandler *ReplayHandler,
	subscriptionHandler *SubscriptionHandler,
	deliveryHistoryHandler *DeliveryHistoryHandler,
	endpointRepo WebhookEndpointRepository,
	userService middleware.UserContextProvider,
	appCache *cache.Cache,
	rateLimitMiddleware ...middleware.Middleware,
) {
	r.Route("/webhook-endpoints", func(r chi.Router) {
		r.Use(middleware.JWTAuthMiddleware)
		r.Use(middleware.UserContextMiddleware(userService, appCache))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		// List webhook endpoints
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:read"})).
			Get("/", webhookEndpointHandler.GetAll)

		// Get single webhook endpoint
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:read"})).
			Get("/{webhook_endpoint_uuid}", webhookEndpointHandler.Get)

		// Creating an endpoint, editing its URL, or changing its subscriptions
		// decides where tenant events (user and account changes) are delivered —
		// the same "where does data go" change as a client redirect-URI edit, so it
		// takes a fresh step-up (IAM-027).

		// Create webhook endpoint (rate-limited + capped)
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:create"}), middleware.RequireStepUp).
			With(RateLimitAndCapMiddleware(endpointRepo)).
			Post("/", webhookEndpointHandler.Create)

		// Update webhook endpoint
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:update"}), middleware.RequireStepUp).
			Put("/{webhook_endpoint_uuid}", webhookEndpointHandler.Update)

		// Delete webhook endpoint
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:delete"}), middleware.RequireStepUp).
			Delete("/{webhook_endpoint_uuid}", webhookEndpointHandler.Delete)

		// Update webhook endpoint status
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:update"}), middleware.RequireStepUp).
			Patch("/{webhook_endpoint_uuid}/status", webhookEndpointHandler.UpdateStatus)

		// Manage endpoint subscriptions
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:read"})).
			Get("/{webhook_endpoint_uuid}/subscriptions", subscriptionHandler.ListSubscriptions)

		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:update"}), middleware.RequireStepUp).
			Post("/{webhook_endpoint_uuid}/subscriptions", subscriptionHandler.AddSubscription)

		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:update"}), middleware.RequireStepUp).
			Delete("/{webhook_endpoint_uuid}/subscriptions", subscriptionHandler.RemoveSubscription)

		// Delivery history
		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:read"})).
			Get("/{webhook_endpoint_uuid}/deliveries", deliveryHistoryHandler.GetDeliveries)
	})

	r.Route("/webhook-replay", func(r chi.Router) {
		r.Use(middleware.JWTAuthMiddleware)
		r.Use(middleware.UserContextMiddleware(userService, appCache))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		r.With(middleware.PermissionMiddleware([]string{"webhook-endpoint:update"}), middleware.RequireStepUp).
			Post("/", replayHandler.ReplayDelivery)
	})
}
