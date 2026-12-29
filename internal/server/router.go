package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/shared"

	"github.com/go-chi/chi/v5"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/dashboard"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/federation"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/mfa"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/authctx"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	securityMiddleware "github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// buildInternalRouter constructs the chi router for the internal API (port 8080, VPN access only).
func buildInternalRouter(h *handlers, application *Application) http.Handler {
	r := chi.NewRouter()
	userProvider := newMiddlewareUserContextProvider(application.UserService, application.SessionService)
	// Every management route gets the platform's per-tenant ceiling first, then
	// the tenant's own (editable) limiter, which can only be stricter (MTN-019).
	tenantRateLimit := securityMiddleware.OptionalMiddleware(
		securityMiddleware.ManagementTenantRateLimitMiddleware(application.RedisClient, config.ManagementTenantRateLimitPerMinute),
		securityMiddleware.TenantRequestRateLimitMiddleware(application.RedisClient, application.TenantSettingService),
	)

	mountCommonMiddleware(r, securityMiddleware.InternalCORSMiddleware)
	mountRequestDependencies(r, application)

	// Health / readiness probes (no auth, no rate-limit)
	r.Get("/health", handleHealth)
	r.Get("/healthz", handleHealthz)
	r.Get("/ready", handleReady(application, true))
	r.Get("/readyz", handleReady(application, true))
	r.Get("/livez", handleLivez)

	// OpenAPI 3.1 spec — internal port only
	r.Get("/openapi.json", ServeOpenAPISpec)

	r.Route("/api/v1", func(v1 chi.Router) {
		// The service-facing PDP (policy bundle + authorize) is called with a
		// service's own client_credentials token, so it sits outside the
		// management-client guard below (IAM-007).
		iam.PDPRoute(v1, h.authorization, application.TenantStatusReader,
			securityMiddleware.PDPRateLimitMiddleware(application.RedisClient, config.GRPCRateLimitPerMinute, config.PDPRateLimitPerMinute))

		v1.Group(func(api chi.Router) {
			// Audience guard: the internal API is the first-party management surface.
			// Reject any presented JWT that wasn't minted for the management
			// (auth-console) client, so a token issued to some other public client
			// can't be replayed here. Token-less (setup, public tenant reads)
			// requests pass through to their own auth rules.
			api.Use(securityMiddleware.RequireManagementClient(application.ClientService))

			// Audit floor (PLT-013): every authenticated mutation here gets a
			// management_audit_log row, even when its handler does not audit.
			api.Use(auditlog.Backstop(application.AuditLogger))

			// Setup Routes (no authentication required)
			setup.SetupRoute(api, h.setup, securityMiddleware.IPRateLimitMiddleware(application.RedisClient, 10, time.Minute))

			// Interactive authentication and account self-management are
			// public-only (the console signs in through the hosted identity app);
			// this surface only reads profiles, for avatars.
			user.ProfileSelfReadRoute(api, h.profile, userProvider, application.Cache, tenantRateLimit)

			// Management Routes (internal access only)
			tenant.TenantRoute(api, h.tenant, userProvider, application.Cache, tenantRateLimit)
			iam.ServiceRoute(api, h.service, userProvider, application.Cache, tenantRateLimit)
			iam.APIRoute(api, h.api, userProvider, application.Cache, tenantRateLimit)
			iam.PermissionRoute(api, h.permission, userProvider, application.Cache, tenantRateLimit)
			iam.PolicyRoute(api, h.policy, h.policyHistory, h.role, userProvider, application.Cache, tenantRateLimit)
			idp.IdentityProviderRoute(api, h.identityProvider, h.federation, userProvider, application.Cache, tenantRateLimit)
			client.ClientRoute(api, h.client, userProvider, application.Cache, tenantRateLimit)
			iam.RoleRoute(api, h.role, userProvider, application.Cache, tenantRateLimit)
			user.UserRoute(api, h.user, h.profile, h.userTrustedDevice, h.userConsent, userProvider, application.Cache, tenantRateLimit)
			user.UserTrustedDeviceRoute(api, h.userTrustedDevice, userProvider, application.Cache, tenantRateLimit)
			// Admin erasure only. Erasing your OWN account is self-service and is
			// mounted on the public surface for the identity app.
			user.DataErasureAdminRoute(api, h.dataErasure, h.account, userProvider, application.Cache, tenantRateLimit)
			invite.InviteRoute(api, h.invite, userProvider, application.Cache, tenantRateLimit)
			idp.RegistrationFlowRoute(api, h.registrationFlow, userProvider, application.Cache, tenantRateLimit)
			secpolicy.SecuritySettingRoute(api, h.securitySetting, userProvider, application.Cache, tenantRateLimit)
			secpolicy.IPRestrictionRuleRoute(api, h.ipRestrictionRule, userProvider, application.Cache, tenantRateLimit)
			branding.EmailTemplateRoute(api, h.emailTemplate, userProvider, application.Cache, tenantRateLimit)
			branding.SMSTemplateRoute(api, h.smsTemplate, userProvider, application.Cache, tenantRateLimit)
			branding.BrandingRoute(api, h.branding, h.brandImage, userProvider, application.Cache, tenantRateLimit)
			tenant.TenantSettingRoute(api, h.tenantSetting, userProvider, application.Cache, tenantRateLimit)
			notifier.EmailConfigRoute(api, h.emailConfig, userProvider, application.Cache, tenantRateLimit)
			notifier.SMSConfigRoute(api, h.smsConfig, userProvider, application.Cache, tenantRateLimit)
			deliveryHistoryHandler := webhook.NewDeliveryHistoryHandler(application.WebhookDeliveryHistoryService)
			webhook.WebhookEndpointRoute(api, h.webhookEndpoint, webhook.NewReplayHandler(application.WebhookReplayService), webhook.NewSubscriptionHandler(application.WebhookSubscriptionService), deliveryHistoryHandler, userProvider, application.Cache, tenantRateLimit)
			authevent.AuthEventRoute(api, h.authEvent, userProvider, application.Cache, tenantRateLimit)
			event.ConfigRoute(api, h.eventConfig, h.eventManagement, userProvider, application.Cache, tenantRateLimit)
			// The full variant: Dynamic Client Registration (RFC 7591/7592) and the
			// signing-key lifecycle are withheld from the public plane, so this is
			// the only place they are mounted.
			oauth.OAuthInternalRouteWithRegistration(api, h.oauthToken, h.oauthSigningKey, h.oauthRegister, userProvider, application.Cache, tenantRateLimit)
			auditlog.ManagementAuditLogRoute(api, h.auditLog, userProvider, application.Cache, tenantRateLimit)
			federation.WorkloadIdentityFederationRoute(api, h.wif, userProvider, application.Cache, tenantRateLimit)
			dashboard.DashboardRoute(api, h.dashboard, userProvider, application.Cache, tenantRateLimit)

			// Root IT administers another tenant's users, clients and IAM
			// (MTN-004, Keycloak master-realm style): the same routes and
			// guards, scoped to {tenant_uuid} by the cross-tenant rule.
			api.Route("/admin/tenants/{tenant_uuid}", func(at chi.Router) {
				at.Use(securityMiddleware.JWTAuthMiddleware)
				at.Use(securityMiddleware.UserContextMiddleware(userProvider, application.Cache))
				at.Use(securityMiddleware.CrossTenantRoute(application.tenantIDByUUID))
				user.UserRoute(at, h.user, h.profile, h.userTrustedDevice, h.userConsent, userProvider, application.Cache, tenantRateLimit)
				client.ClientRoute(at, h.client, userProvider, application.Cache, tenantRateLimit)
				iam.RoleRoute(at, h.role, userProvider, application.Cache, tenantRateLimit)
				iam.PermissionRoute(at, h.permission, userProvider, application.Cache, tenantRateLimit)
				iam.PolicyRoute(at, h.policy, h.policyHistory, h.role, userProvider, application.Cache, tenantRateLimit)
				iam.ServiceRoute(at, h.service, userProvider, application.Cache, tenantRateLimit)
				iam.APIRoute(at, h.api, userProvider, application.Cache, tenantRateLimit)
			})

			// "Signed in as" only. Account MANAGEMENT — email, phone, username,
			// password, deletion, export, sessions, consent — is the identity app's,
			// and the console links out to it rather than carrying its own copy.
			user.AccountSelfReadRoute(api, h.account, userProvider, application.Cache, tenantRateLimit)
			// Internal MFA routes (authenticated): the step-up ceremony the console
			// needs to satisfy its own sensitive actions, plus admin remediation.
			// Self-service factor enrollment is the identity app's.
			mfa.MFAInternalRoute(api, h.mfa, userProvider, application.Cache, tenantRateLimit)
			//
			// FederationIdentityRoute (self-service identity link/unlink) is NOT
			// mounted here: linking your own upstream identity is account management,
			// so it lives on the public surface with the rest of it. The console never
			// called it.
			//
			// FederationPublicRoute is likewise absent, for a different and stronger
			// reason. It carries interactive authentication and TOKEN ISSUANCE —
			// /federation/token and
			// /federation/saml/exchange all mint an end-user JWT from an upstream
			// credential — which is data-plane work, not management. Minting user
			// sessions is a privilege boundary the management surface should not
			// cross, and the callers are browsers and upstream IdPs (a SAML ACS POST
			// arrives from the IdP) which can neither present a management client nor
			// reach this port once it is VPN-only.
		})
	})
	return r
}

// buildManagementRouter constructs the management router for probes, metrics,
// and machine-readable specs. It should be bound to a private management port.
func buildManagementRouter(application *Application) http.Handler {
	r := chi.NewRouter()
	mountCommonMiddleware(r, securityMiddleware.InternalCORSMiddleware)

	r.Get("/health", handleHealth)
	r.Get("/healthz", handleHealthz)
	r.Get("/ready", handleReady(application, true))
	r.Get("/readyz", handleReady(application, true))
	r.Get("/livez", handleLivez)
	r.Get("/openapi.json", ServeOpenAPISpec)
	r.Handle("/metrics", promhttp.Handler())

	return r
}

// buildPublicRouter constructs the chi router for the public API (port 8081, public internet).
func buildPublicRouter(h *handlers, application *Application) http.Handler {
	r := chi.NewRouter()
	userProvider := newMiddlewareUserContextProvider(application.UserService, application.SessionService)
	tenantRateLimit := securityMiddleware.TenantRequestRateLimitMiddleware(
		application.RedisClient,
		application.TenantSettingService,
	)
	tenantMaintenance := securityMiddleware.TenantMaintenanceMiddleware(application.TenantSettingService)
	tenantIPRestriction := securityMiddleware.TenantIPRestrictionMiddleware(&ipRestrictionAdapter{repo: application.IPRestrictionRuleRepo})
	// The status gate rides along here so the OAuth surface and the cookie-auth
	// account routes are covered too — a suspended tenant must not be able to run
	// an authorize flow or keep using its account pages, not merely be stopped at
	// the login form.
	tenantStatusGate := securityMiddleware.AuthEndpointTenantStatusMiddleware(
		application.TenantGateResolver,
	)
	tenantRuntimeMiddleware := []securityMiddleware.Middleware{tenantMaintenance, tenantIPRestriction, tenantRateLimit, tenantStatusGate}

	// Pre-auth IP restriction for the credential surface (login, register,
	// password reset, SMS, magic link, recovery, OAuth). Keyed on the tenant the
	// request authenticates against (its client_id) and its subdomain tenant, so
	// a tenant's "authenticate only from these IPs" policy holds from any host
	// (TEN-001). Fails closed when a tenant or its rules cannot be loaded.
	authEndpointIPRestriction := securityMiddleware.AuthEndpointIPRestrictionMiddleware(
		&ipRestrictionAdapter{repo: application.IPRestrictionRuleRepo},
		application.TenantGateResolver,
	)

	// Pre-auth maintenance gate for the credential surface: an end-user cannot
	// authenticate while their tenant is in a maintenance window (keyed like the
	// IP gate; the console client and console host stay open for operators).
	authEndpointMaintenance := securityMiddleware.AuthEndpointMaintenanceMiddleware(
		application.TenantSettingService,
		application.TenantGateResolver,
	)

	// Pre-auth tenant lifecycle gate: a suspended/inactive tenant cannot mint a
	// session. Same scoping as the maintenance gate so operators keep console
	// access to the tenant they need to reactivate.
	authEndpointTenantStatus := securityMiddleware.AuthEndpointTenantStatusMiddleware(
		application.TenantGateResolver,
		// A pending tenant's first owner registers from root IT's invite (MTN-006).
		"/api/v1/register/invite",
		// The page asks these on the way: whether there is a session, which a
		// pending tenant never has, and whether the new password is good enough.
		// Refused, it said that the organization is not available (TEN-031).
		"/api/v1/refresh-token",
		"/api/v1/password/check",
	)

	mountCommonMiddleware(r, securityMiddleware.CORSMiddleware(application.CORSOrigins))
	mountRequestDependencies(r, application)

	// Health / readiness probes: registered on the bare mux so a load balancer
	// sharing one egress IP is never throttled, and status-only — dependency
	// state and version stay on the internal and management ports (PLT-031).
	r.Get("/health", handleHealth)
	r.Get("/healthz", handleHealthz)
	r.Get("/ready", handleReady(application, false))
	r.Get("/readyz", handleReady(application, false))
	r.Get("/livez", handleHealthz)

	// Every other public route: one budget per client (IPv6 per /64) across all
	// paths; credential routes add their own per-route budget below.
	routeMiddleware := []func(http.Handler) http.Handler{
		// The token and introspection endpoints are machine-to-machine with
		// their own per-client limiter (OAU-008, TOK-007); a busy backend or
		// resource server on one IP must not hit the shared per-IP ceiling.
		securityMiddleware.ClientRateLimitMiddleware(application.RedisClient, config.PublicRatePerMinute, time.Minute, "/api/v1/oauth/token", "/api/v1/oauth/introspect"),
	}
	// Multi-issuer auth middleware: intercepts foreign OIDC ID tokens (Mode B)
	// and resolves the principal before UserContextMiddleware runs. Maintainerd
	// tokens and unauthenticated requests pass through unchanged.
	if application.FederationService != nil && application.IDPRepo != nil && application.IDPAllowedAudienceRepo != nil {
		routeMiddleware = append(routeMiddleware, buildMultiIssuerMiddleware(application))
	}
	limited := r.With(routeMiddleware...)

	// OpenID Connect discovery endpoints (root-level, fully public)
	oauth.OAuthDiscoveryRoute(limited, h.oauthDiscovery)

	// Per address: every request to the routes that create an account or send a
	// message, and only the failed ones to the routes that check a credential. An
	// office behind one address signs in all at once (PLT-064).
	authRateLimit := securityMiddleware.IPRateLimitMiddleware(application.RedisClient, config.AuthRatePerMinute, time.Minute)
	authFailLimit := securityMiddleware.FailedAttemptRateLimitMiddleware(application.RedisClient, config.AuthFailRatePerMinute, time.Minute)
	// The token endpoint is machine-to-machine: it is limited per authenticated
	// client, and per IP only on failed requests (OAU-008).
	oauthTokenRateLimit := securityMiddleware.OAuthTokenRateLimitMiddleware(application.RedisClient, config.OAuthTokenFailRatePerMinute, config.OAuthTokenClientRatePerMinute, time.Minute)

	limited.Route("/api/v1", func(api chi.Router) {
		// Public Tenant Routes (no authentication required - for login page)
		// Only exposes GET /tenant/ and GET /tenant/{identifier} — management endpoints
		// are intentionally absent from the public surface.
		tenant.TenantPublicRoute(api, h.tenant)

		// Public Client Lookup (no auth required - identity app uses this to
		// resolve client_id → tenant for branding and auth context)
		client.ClientPublicRoute(api, h.client)

		// Rate-limited credential endpoints, IP-restricted per the request's
		// subdomain tenant.
		api.Group(func(rl chi.Router) {
			rl.Use(authRateLimit)
			rl.Use(authEndpointIPRestriction)
			rl.Use(authEndpointMaintenance)
			rl.Use(authEndpointTenantStatus)
			authn.RegisterPublicRoute(rl, h.register)
			authn.ForgotPasswordPublicRoute(rl, h.forgotPassword)
			// Cancelling a pending account deletion spends an emailed token,
			// so it shares the reset-password ceiling (D1).
			user.AccountDeletionCancelRoute(rl, h.account)
			authn.ResetPasswordPublicRoute(rl, h.resetPassword)
			// Email verification and magic link send mail and accept short
			// codes/tokens, so they share the strict per-IP ceiling (AUN-003).
			authn.EmailVerificationPublicRoute(rl, h.emailVerification)
			authn.MagicLinkPublicRoute(rl, h.magicLink)
		})
		// Credential checks: only failed attempts spend the address's budget.
		api.Group(func(rl chi.Router) {
			rl.Use(authFailLimit)
			rl.Use(authEndpointIPRestriction)
			rl.Use(authEndpointMaintenance)
			rl.Use(authEndpointTenantStatus)
			authn.LoginPublicRoute(rl, h.login)
			authn.MagicLinkVerifyPublicRoute(rl, h.magicLink)
			// Account recovery via backup code verifies a password and mints a
			// full token set, like a sign-in.
			user.RecoveryRoute(rl, h.account)
		})

		// Remaining public authentication routes.
		invite.InvitePublicRoute(api, h.invite)
		authn.RegistrationContextPublicRoute(api, h.registrationContext)

		// Cookie-auth state-changing routes — apply CSRF protection
		api.Group(func(cookieAuth chi.Router) {
			cookieAuth.Use(securityMiddleware.CSRFMiddleware)
			// These routes authorize on the SUBJECT alone, so any valid access
			// token for the user passes. Without this guard a token minted for a
			// third-party OAuth client the user consented to for `openid profile`
			// could change their email, rotate their password, revoke their
			// sessions, or strip their MFA. Cookie-borne sessions are first-party
			// by construction and pass through.
			cookieAuth.Use(securityMiddleware.RequireFirstPartyClient(application.ClientService))
			user.ProfileRoute(cookieAuth, h.profile, userProvider, application.Cache, tenantRuntimeMiddleware...)
			user.UserSettingRoute(cookieAuth, h.userSetting, userProvider, application.Cache, tenantRuntimeMiddleware...)
			user.AccountRoute(cookieAuth, h.account, h.userConsent, userProvider, application.Cache, h.mfa.RequirePolicyStepUp, tenantRuntimeMiddleware...)
			user.UserTrustedDeviceRoute(cookieAuth, h.userTrustedDevice, userProvider, application.Cache, tenantRuntimeMiddleware...)
			mfa.MFAPublicRoute(cookieAuth, h.mfa, userProvider, application.Cache, tenantRuntimeMiddleware...)
			idp.FederationIdentityRoute(cookieAuth, h.federation, userProvider, application.Cache, tenantRuntimeMiddleware...)
			// Account-link confirmation attaches a provider identity to the
			// caller's existing account, so it belongs behind the same first-party
			// guard as the rest of the self-service surface. Mounted outside it, a
			// third-party token could drive an identity link on the user's account.
			authn.AccountLinkConfirmRoute(cookieAuth, h.accountLink, userProvider, application.Cache, tenantRuntimeMiddleware...)
		})

		// The OAuth surface mints and refreshes tokens on its own (token, PAR,
		// device authorization, CIBA, authorize), so it sits behind the same
		// pre-auth tenant gates as the login group. Before, /oauth/token and its
		// siblings had none, and a suspended or IP-restricted tenant kept issuing
		// and refreshing tokens (TEN-001).
		api.Group(func(oa chi.Router) {
			oa.Use(authEndpointIPRestriction)
			oa.Use(authEndpointMaintenance)
			oa.Use(authEndpointTenantStatus)
			oauth.OAuthPublicRoute(oa, h.oauthAuthorize, h.oauthConnections, h.oauthToken, h.oauthTokenExchange, h.oauthConsent, h.oauthUserInfo, h.oauthPAR, h.oauthDevice, h.oauthSession, h.oauthCIBA, h.oauthRegister, userProvider, application.Cache, application.ClientService, oauthTokenRateLimit, tenantRuntimeMiddleware...)
		})

		// Federation (public, no cookie auth). Its token-minting routes get the
		// same strict limit and tenant gates as /login (IDP-011).
		idp.FederationPublicRoute(api, h.federation, authFailLimit, authEndpointIPRestriction, authEndpointMaintenance, authEndpointTenantStatus)
		// SMS login (unauthenticated, client-scoped) — a credential entry point,
		// so IP-restricted per the request's subdomain tenant.
		api.Group(func(sms chi.Router) {
			sms.Use(authRateLimit) // unauthenticated, billable sends (PLT-003)
			sms.Use(authEndpointIPRestriction)
			sms.Use(authEndpointMaintenance)
			sms.Use(authEndpointTenantStatus)
			authn.SMSLoginPublicRoute(sms, h.smsLogin)
		})
		// Public branding (colors + logo, non-sensitive, no auth)
		branding.BrandingPublicRoute(api, h.branding, h.brandImage)
	})

	return r
}

// cors differs per plane: the public plane honours client-registered origins,
// the internal and management planes only the env allow-list (TOK-017).
func mountCommonMiddleware(r chi.Router, cors func(http.Handler) http.Handler) {
	// Global security middleware for SOC2/ISO27001 compliance
	r.Use(securityMiddleware.SecurityHeadersMiddleware)
	r.Use(securityMiddleware.SecurityContextMiddleware)

	// Structured JSON access logging — must follow SecurityContextMiddleware
	// so that request_id is available for log correlation.
	r.Use(securityMiddleware.LoggingMiddleware)

	// Recovery — after the request ID is set (panic logs correlate) and inside
	// the access log (which then records the 500) (PLT-014).
	r.Use(securityMiddleware.RecoveryMiddleware)

	// Global DoS protection with reasonable limits
	r.Use(securityMiddleware.RequestSizeLimitMiddleware(1 << 20)) // 1 MiB; multipart upload routes get their own cap
	r.Use(securityMiddleware.TimeoutMiddleware(60 * time.Second)) // 60s global timeout

	// CORS allow-list and Content-Type enforcement
	r.Use(cors)
	r.Use(securityMiddleware.EnforceJSONContentType)

	// ?include_total=false on any list endpoint skips its COUNT (D2).
	r.Use(securityMiddleware.IncludeTotalMiddleware)
}

// mountRequestDependencies puts on every request what the route middlewares
// need from the application, so none of it is process-wide state that a second
// application in the process would take over (ARC-003).
func mountRequestDependencies(r chi.Router, application *Application) {
	// The one cross-tenant authorizer reads its policy from the request (MTN-004).
	r.Use(securityMiddleware.CrossTenantPolicyMiddleware(application.CrossTenantPolicy))
	r.Use(securityMiddleware.TenantRefsMiddleware(application.TenantRefs))
	r.Use(securityMiddleware.StepUpTTLMiddleware(&stepUpTTLAdapter{svc: application.SecuritySettingService}))
	r.Use(securityMiddleware.AccessDeniedMiddleware(accessDeniedRecorder(application.AuthEventService)))
	// Resource-side DPoP enforcement (RFC 9449 §7.1): a token issued with a
	// cnf.jkt binding is refused without a matching proof, or the binding would
	// protect nothing.
	r.Use(securityMiddleware.DPoPBindingMiddleware(
		func(ctx context.Context, proof, method, requestURL, accessToken, cnfJKT string) error {
			_, err := dpop.ValidateResourceRequest(ctx, proof, method, requestURL, accessToken, cnfJKT, application.Cache)
			return err
		},
		// htu is compared against the public URL of the endpoint, not the internal
		// one the request happened to arrive on.
		func(r *http.Request) string { return securityMiddleware.DPoPPublicURL(r, r.URL.Path) },
	))
}

// accessDeniedRecorder writes the durable AUTHZ/failure event of a request
// refused for want of a permission (NIST AU-2, PCI 10.2.4). The denial is also
// metered (security_denials_total) for alerting.
func accessDeniedRecorder(events authevent.AuthEventService) func(context.Context, securityMiddleware.AccessDenied) {
	return func(ctx context.Context, d securityMiddleware.AccessDenied) {
		if events == nil {
			return
		}
		events.Log(ctx, authevent.AuthEventInput{
			TenantID:    d.TenantID,
			ActorUserID: &d.ActorUserID,
			IPAddress:   d.IP,
			Category:    authevent.AuthEventCategoryAuthz,
			EventType:   authevent.AuthEventTypeAuthzFail,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr(fmt.Sprintf("Access denied: missing one of required permissions %v", d.RequiredPermissions)),
		})
	}
}

type stepUpTTLAdapter struct {
	svc secpolicy.SecuritySettingService
}

func (a *stepUpTTLAdapter) StepUpTTLSecondsByTenant(ctx context.Context, tenantID int64) int64 {
	if a.svc == nil {
		return 0
	}
	cfg, err := a.svc.GetMFAConfig(ctx, tenantID)
	if err != nil || cfg == nil {
		return 0
	}
	minutes, _ := cfg["step_up_ttl_minutes"].(float64)
	if minutes <= 0 {
		return 0
	}
	return int64(minutes) * 60
}

type ipRestrictionAdapter struct {
	repo IPRestrictionRuleReader
}

func (a *ipRestrictionAdapter) GetActiveIPRestrictions(ctx context.Context, tenantID int64) ([]securityMiddleware.IPRestriction, error) {
	if a.repo == nil {
		return nil, nil
	}
	rules, err := a.repo.FindByTenantIDAndStatus(ctx, tenantID, shared.StatusActive)
	if err != nil {
		return nil, err
	}
	result := make([]securityMiddleware.IPRestriction, len(rules))
	for i, r := range rules {
		result[i] = securityMiddleware.IPRestriction{Type: r.Type, IPAddress: r.IPAddress}
	}
	return result, nil
}

func buildMultiIssuerMiddleware(app *Application) func(http.Handler) http.Handler {
	return securityMiddleware.MultiIssuerAuthMiddleware(
		func(ctx context.Context, issuer string, audiences []string) ([]securityMiddleware.FederatedIDPRecord, error) {
			idps, err := app.IDPRepo.FindFederatedByIssuerAndAudiences(ctx, issuer, audiences)
			if err != nil {
				return nil, err
			}
			out := make([]securityMiddleware.FederatedIDPRecord, len(idps))
			for i, idp := range idps {
				out[i] = securityMiddleware.FederatedIDPRecord{
					IdentityProviderID:   idp.IdentityProviderID,
					TenantID:             idp.TenantID,
					Provider:             idp.Provider,
					AllowTokenFederation: idp.AllowTokenFederation,
					AllowJITProvisioning: idp.AllowJITProvisioning,
					Status:               idp.Status,
				}
			}
			return out, nil
		},
		func(ctx context.Context, idpID int64) ([]securityMiddleware.FederatedAudienceRecord, error) {
			audiences, err := app.IDPAllowedAudienceRepo.FindByProviderID(ctx, idpID)
			if err != nil {
				return nil, err
			}
			result := make([]securityMiddleware.FederatedAudienceRecord, len(audiences))
			for i, a := range audiences {
				result[i] = securityMiddleware.FederatedAudienceRecord{Audience: a.Audience}
			}
			return result, nil
		},
		func(ctx context.Context, rawToken string, idpID int64, audAllowed func(aud string) bool) (*securityMiddleware.FederatedPrincipal, error) {
			found, err := app.IDPRepo.FindByID(ctx, idpID)
			if err != nil || found == nil {
				return nil, err
			}
			if svc, ok := app.FederationService.(idp.PrincipalResolver); ok {
				p, err := svc.ResolvePrincipal(ctx, rawToken, found, audAllowed)
				if err != nil {
					return nil, err
				}
				return &securityMiddleware.FederatedPrincipal{
					UserID:   p.UserID,
					UserUUID: p.UserUUID,
					TenantID: p.TenantID,
				}, nil
			}
			return nil, err
		},
		func(ctx context.Context, userID int64, tenantID int64) (*authctx.AuthContext, error) {
			usr, err := app.UserService.FindByUserID(ctx, userID)
			if err != nil || usr == nil {
				return nil, err
			}
			uc := toUserContextByTenant(usr, tenantID)
			return &authctx.AuthContext{
				User:     uc.User,
				Tenant:   uc.Tenant,
				Provider: uc.Provider,
				Client:   uc.Client,
			}, nil
		},
	)
}
