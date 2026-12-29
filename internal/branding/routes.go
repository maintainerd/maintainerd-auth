package branding

import (
	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// BrandingRoute registers authenticated branding configuration endpoints.
func BrandingRoute(
	r chi.Router,
	brandingHandler *BrandingHandler,
	imageHandler *BrandImageHandler,
	userService middleware.UserContextProvider,
	appCache *cache.Cache,
	rateLimitMiddleware ...middleware.Middleware,
) {
	r.Route("/branding", func(r chi.Router) {
		r.Use(middleware.JWTAuthMiddleware)
		r.Use(middleware.UserContextMiddleware(userService, appCache))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		r.With(middleware.PermissionMiddleware([]string{"branding:read"})).
			Get("/", brandingHandler.List)
		r.With(middleware.PermissionMiddleware([]string{"branding:create"}), middleware.RequireStepUp).
			Post("/", brandingHandler.Create)
		// For a theme or for the logo of an application.
		r.With(middleware.PermissionMiddleware([]string{"branding:create", "branding:update", "client:create", "client:update"}), middleware.RequireStepUp).
			Post("/images", imageHandler.Upload)
		r.With(middleware.PermissionMiddleware([]string{"branding:update"}), middleware.RequireStepUp).
			Put("/{branding_uuid}", brandingHandler.Update)
		r.With(middleware.PermissionMiddleware([]string{"branding:update"}), middleware.RequireStepUp).
			Patch("/{branding_uuid}/restore", brandingHandler.RestoreSystem)
		r.With(middleware.PermissionMiddleware([]string{"branding:activate"}), middleware.RequireStepUp).
			Patch("/{branding_uuid}/activate", brandingHandler.Activate)
		r.With(middleware.PermissionMiddleware([]string{"branding:delete"}), middleware.RequireStepUp).
			Delete("/{branding_uuid}", brandingHandler.Delete)
	})
}

// BrandingPublicRoute registers the unauthenticated picture endpoints. Mounted on
// the public router (port 8081).
//
// There is no GET /public/branding: it selected a tenant by its internal,
// sequential id, so counting from 1 listed every tenant's branding (MTN-016).
// Frontends get branding by public identifier from the tenant bootstrap
// (GET /tenant?domain=<host>) and GET /tenant/{name}.
func BrandingPublicRoute(r chi.Router, brandingHandler *BrandingHandler, imageHandler *BrandImageHandler) {
	r.Get("/public/branding/images/{image_id}", imageHandler.Serve)
	r.Get("/public/branding/{branding_id}/logo", brandingHandler.ServeLogo)
}

func EmailTemplateRoute(
	r chi.Router,
	emailTemplateHandler *EmailTemplateHandler,
	userService middleware.UserContextProvider,
	appCache *cache.Cache,
	rateLimitMiddleware ...middleware.Middleware,
) {
	r.Route("/email_templates", func(r chi.Router) {
		r.Use(middleware.JWTAuthMiddleware)
		r.Use(middleware.UserContextMiddleware(userService, appCache))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		r.With(middleware.PermissionMiddleware([]string{"email-template:read"})).
			Get("/", emailTemplateHandler.GetAll)
		r.With(middleware.PermissionMiddleware([]string{"email-template:read"})).
			Get("/{email_template_uuid}", emailTemplateHandler.Get)
		r.With(middleware.PermissionMiddleware([]string{"email-template:update"}), middleware.RequireStepUp).
			Put("/{email_template_uuid}", emailTemplateHandler.Update)
		r.With(middleware.PermissionMiddleware([]string{"email-template:update"}), middleware.RequireStepUp).
			Patch("/{email_template_uuid}/status", emailTemplateHandler.UpdateStatus)
	})
}

func SMSTemplateRoute(
	r chi.Router,
	smsTemplateHandler *SMSTemplateHandler,
	userService middleware.UserContextProvider,
	appCache *cache.Cache,
	rateLimitMiddleware ...middleware.Middleware,
) {
	r.Route("/sms_templates", func(r chi.Router) {
		r.Use(middleware.JWTAuthMiddleware)
		r.Use(middleware.UserContextMiddleware(userService, appCache))
		r.Use(middleware.OptionalMiddleware(rateLimitMiddleware...))

		r.With(middleware.PermissionMiddleware([]string{"sms-template:read"})).
			Get("/", smsTemplateHandler.GetAll)
		r.With(middleware.PermissionMiddleware([]string{"sms-template:read"})).
			Get("/{sms_template_uuid}", smsTemplateHandler.Get)
		r.With(middleware.PermissionMiddleware([]string{"sms-template:update"}), middleware.RequireStepUp).
			Put("/{sms_template_uuid}", smsTemplateHandler.Update)
		r.With(middleware.PermissionMiddleware([]string{"sms-template:update"}), middleware.RequireStepUp).
			Patch("/{sms_template_uuid}/status", smsTemplateHandler.UpdateStatus)
	})
}
