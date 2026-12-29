package server

import (
	"context"

	"github.com/google/uuid"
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
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/dpop"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/redis/go-redis/v9"
)

// The interfaces below are what the middleware and health checks need of the
// stores behind them: reads only (ARC-009).

// DatabasePinger reports whether the database answers.
type DatabasePinger interface {
	PingContext(ctx context.Context) error
}

// ActorReader loads the user a gRPC call acts for.
type ActorReader interface {
	FindByUUID(ctx context.Context, uuid any, preloads ...string) (*user.User, error)
}

// FederatedProviderReader finds the provider behind an externally issued token.
type FederatedProviderReader interface {
	FindByID(ctx context.Context, id any, preloads ...string) (*idp.IdentityProvider, error)
	FindFederatedByIssuerAndAudiences(ctx context.Context, issuer string, audiences []string) ([]idp.IdentityProvider, error)
}

// AllowedAudienceReader lists the audiences a provider's tokens may carry.
type AllowedAudienceReader interface {
	FindByProviderID(ctx context.Context, idpID int64) ([]idp.IdentityProviderAllowedAudience, error)
}

// IPRestrictionRuleReader lists a tenant's IP rules.
type IPRestrictionRuleReader interface {
	FindByTenantIDAndStatus(ctx context.Context, tenantID int64, status string) ([]secpolicy.IPRestrictionRule, error)
}

// Application is the server package's dependency bundle. It intentionally
// mirrors the service surface the HTTP and gRPC transports need without
// depending on the app package's broader wiring graph.
type Application struct {
	// Database answers the health checks; nil reads as unavailable. The transport
	// gets no handle to query with (ARC-009).
	Database    DatabasePinger
	RedisClient *redis.Client
	Cache       *cache.Cache

	ServiceService               iam.ServiceService
	APIService                   iam.APIService
	PermissionService            iam.PermissionService
	PolicyService                iam.PolicyService
	TenantService                tenant.TenantService
	TenantMemberService          tenant.TenantMemberService
	TenantClientBrandingReader   tenant.PublicClientBrandingReader
	IdentityProviderService      idp.IdentityProviderService
	ClientService                client.ClientService
	RoleService                  iam.RoleService
	UserService                  user.UserService
	RegisterService              authn.RegisterService
	RegistrationContextService   authn.RegistrationContextService
	LoginService                 authn.LoginService
	ProfileService               user.ProfileService
	UserSettingService           user.UserSettingService
	UserConsentService           user.UserConsentService
	UserTrustedDeviceService     user.UserTrustedDeviceService
	UserRepo                     ActorReader
	InviteService                invite.InviteService
	ForgotPasswordService        authn.ForgotPasswordService
	ResetPasswordService         authn.ResetPasswordService
	EmailVerificationService     authn.EmailVerificationService
	MagicLinkService             authn.MagicLinkService
	SetupService                 setup.SetupService
	RegistrationFlowService      idp.RegistrationFlowService
	SecuritySettingService       secpolicy.SecuritySettingService
	IPRestrictionRuleService     secpolicy.IPRestrictionRuleService
	EmailTemplateService         branding.EmailTemplateService
	SMSTemplateService           branding.SMSTemplateService
	BrandingService              branding.BrandingService
	BrandImageService            branding.BrandImageService
	TenantSettingService         tenant.TenantSettingService
	EmailConfigService           notifier.EmailConfigService
	SMSConfigService             notifier.SMSConfigService
	WebhookEndpointService       webhook.WebhookEndpointService
	AuthEventService             authevent.AuthEventService
	AuthorizationService         iam.ServiceAuthorizationService
	OAuthAuthorizeService        oauth.OAuthAuthorizeService
	OAuthConnectionsService      oauth.OAuthConnectionsService
	OAuthTokenService            oauth.OAuthTokenService
	OAuthConsentService          oauth.OAuthConsentService
	OAuthPARService              oauth.OAuthPARService
	OAuthDeviceService           oauth.OAuthDeviceService
	OAuthTokenExchangeService    oauth.OAuthTokenExchangeService
	OAuthSessionService          oauth.OAuthSessionService
	OAuthCIBAService             oauth.OAuthCIBAService
	OAuthRegisterService         oauth.OAuthRegisterService
	AccountService               user.AccountService
	SessionService               authn.SessionService
	UserSessionService           user.SessionLister
	SMSLoginService              authn.SMSLoginService
	MFAService                   mfa.MFAService
	WebAuthnService              mfa.WebAuthnService
	FederationService            idp.FederationService
	IDPRepo                      FederatedProviderReader
	IDPAllowedAudienceRepo       AllowedAudienceReader
	EventTypeService             event.EventTypeService
	TenantEventTypeConfigService event.TenantEventTypeConfigService
	EventRouteService            event.EventRouteService
	// Webhook management wiring (subscription + replay handlers, endpoint repo
	// for the per-tenant creation cap).
	WebhookSubscriptionService        webhook.SubscriptionService
	WebhookReplayService              webhook.ReplayService
	IPRestrictionRuleRepo             IPRestrictionRuleReader
	AuditLogger                       auditlog.ManagementAuditLogger
	AuditLogReader                    auditlog.ManagementAuditLogReader
	DashboardService                  dashboard.Service
	WebhookDeliveryHistoryService     webhook.DeliveryHistoryService
	KeyRotationService                oauth.KeyRotationService
	TokenRevocationService            oauth.TokenRevocationService
	WorkloadIdentityFederationService federation.WorkloadIdentityFederationService
	OAuthWorkloadExchanger            oauth.WorkloadIdentityExchanger
	DataErasureService                user.DataErasureService
	AccountLinkService                authn.AccountLinkRequestService
	OAuthDPoPNonceRepo                dpop.NonceStore
	DPoPRequirementResolver           oauth.DPoPRequirementResolver
	// TenantGateResolver keys the pre-auth IP, maintenance and status gates on
	// the tenant a request authenticates against (TEN-001).
	TenantGateResolver middleware.TenantGateResolver
	// TenantStatusReader backs the post-auth tenant status check on session-less
	// credentials (MTN-003).
	TenantStatusReader middleware.TenantStatusReader
	// CrossTenantPolicy backs the one cross-tenant (root IT) authorizer,
	// middleware.AuthorizeCrossTenant, on REST and gRPC (MTN-004).
	CrossTenantPolicy middleware.CrossTenantPolicy
	// CORSOrigins is the client registry the public CORS middleware consults;
	// nil means only CORS_ALLOWED_ORIGINS.
	CORSOrigins middleware.CORSOriginResolver
	// TenantRefs maps tenant ids to their token uuids. Installed on every REST
	// and gRPC request; nil resolves nothing (ARC-003).
	TenantRefs shared.TenantRefResolver
}

// tenantIDByUUID resolves a live tenant's id for the cross-tenant admin
// routes; 0 when there is none.
func (a *Application) tenantIDByUUID(ctx context.Context, tenantUUID uuid.UUID) (int64, error) {
	if a == nil || a.TenantService == nil {
		return 0, nil
	}
	t, err := a.TenantService.GetByUUID(ctx, tenantUUID)
	if err != nil || t == nil {
		return 0, err
	}
	return t.TenantID, nil
}
