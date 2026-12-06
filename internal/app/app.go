package app

import (
	"context"
	"fmt"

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
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type App struct {
	DB          *gorm.DB
	RedisClient *redis.Client
	Cache       *cache.Cache
	// Services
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
	ProfileRepo                  user.ProfileRepository
	UserSettingService           user.UserSettingService
	UserConsentService           user.UserConsentService
	UserTrustedDeviceService     user.UserTrustedDeviceService
	UserRepo                     user.UserRepository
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
	IDPRepo                      idp.IdentityProviderRepository
	IDPAllowedAudienceRepo       idp.IdentityProviderAllowedAudienceRepository
	EventService                 event.EventService
	EventTypeService             event.EventTypeService
	TenantEventTypeConfigService event.TenantEventTypeConfigService
	EventRouteService            event.EventRouteService
	// Webhook management wiring used by the REST router.
	WebhookEndpointRepo               webhook.WebhookEndpointRepository
	WebhookSubscriptionHandler        *webhook.SubscriptionHandler
	WebhookReplayHandler              *webhook.ReplayHandler
	IPRestrictionRuleRepo             secpolicy.IPRestrictionRuleRepository
	AuditLogger                       auditlog.ManagementAuditLogger
	AuditLogReader                    auditlog.ManagementAuditLogReader
	DashboardService                  dashboard.Service
	WebhookDeliveryHistoryService     webhook.DeliveryHistoryService
	KeyRotationService                oauth.KeyRotationService
	TokenRevocationService            oauth.TokenRevocationService
	TokenRevocationRepo               oauth.OAuthTokenRevocationRepository
	WorkloadIdentityFederationService federation.WorkloadIdentityFederationService
	// OAuthWorkloadExchanger lets /oauth/token exchange external OIDC workload
	// tokens (section 3.21) without oauth importing federation.
	OAuthWorkloadExchanger  oauth.WorkloadIdentityExchanger
	DataErasureService      user.DataErasureService
	AccountLinkService      authn.AccountLinkRequestService
	OAuthDPoPNonceRepo      oauth.OAuthDPoPNonceRepository
	DPoPRequirementResolver oauth.DPoPRequirementResolver
	TenantGateResolver      middleware.TenantGateResolver
	// TenantStatusReader backs the post-auth tenant status check on session-less
	// credentials (MTN-003).
	TenantStatusReader middleware.TenantStatusReader
	// CrossTenantPolicy backs the one cross-tenant (root IT) authorizer,
	// middleware.AuthorizeCrossTenant, on REST and gRPC (MTN-004).
	CrossTenantPolicy middleware.CrossTenantPolicy
	// CORSOrigins is the client registry the public CORS middleware consults.
	CORSOrigins middleware.CORSOriginResolver
	// TenantRefs maps tenant ids to their token uuids; the server installs it on
	// every request (ARC-003).
	TenantRefs shared.TenantRefResolver

	// Ports cmd/server hands to the background workers, so none of them takes a
	// *gorm.DB (ARC-014). ExpiredRowPurges are oauth's purges, then the other
	// domains', each through the table owner's repository (ARC-004).
	ExpiredRowPurges    []database.ExpiredRowPurge
	CleanupLock         oauth.CleanupLock
	AuthEventPartitions *authevent.PartitionStore
	TenantRetention     tenant.RetentionPurger

	// Event workers NewApp built idle; cmd/server runs them (ARC-014).
	relay           *event.Relay
	retrier         *event.BackgroundRetrier
	retentionRunner *event.RetentionRunner
	writeGate       *event.WriteGate
	amqpClose       func() // nil when the broker is disabled
}

// BackgroundWorkers returns the event workers' Run funcs, relay first. The
// caller runs each until its ctx is cancelled and waits for them to return
// before calling Shutdown.
func (a *App) BackgroundWorkers() []func(context.Context) {
	var workers []func(context.Context)
	if a.relay != nil {
		workers = append(workers, a.relay.Run)
	}
	if a.retrier != nil {
		workers = append(workers, a.retrier.Run)
	}
	if a.retentionRunner != nil {
		workers = append(workers, a.retentionRunner.Run)
	}
	if a.writeGate != nil {
		workers = append(workers, a.writeGate.Run)
	}
	return workers
}

// Shutdown closes the broker connection, Redis and the database pool. Call it
// once, after the servers have drained and the background workers returned
// (the relay is the only broker publisher).
func (a *App) Shutdown() {
	if a.amqpClose != nil {
		a.amqpClose()
	}
	if a.RedisClient != nil {
		_ = a.RedisClient.Close()
	}
	if a.DB != nil {
		if sqlDB, err := a.DB.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
}

// NewApp wires the full dependency graph in two focused steps:
//  1. initRepos    — every repository, bound to db
//  2. initServices — every service, consuming repos
//
// internal/server builds the handlers, except the two webhook management
// handlers, which need the delivery path built here.
func NewApp(ctx context.Context, db *gorm.DB, redisClient *redis.Client) (*App, error) {
	// The one clock every expiry, TTL and grace-window decision reads (TST-027).
	clk := clock.Clock(clock.Real{})
	r := initRepos(db, clk)
	appCache := cache.New(redisClient)
	s, err := initServices(ctx, db, r, appCache, redisClient, clk)
	if err != nil {
		return nil, fmt.Errorf("service init failed: %w", err)
	}

	return &App{
		DB:                  db,
		RedisClient:         redisClient,
		Cache:               appCache,
		ExpiredRowPurges:    expiredRowPurges(r, db),
		CleanupLock:         oauth.NewCleanupLock(db),
		AuthEventPartitions: authevent.NewPartitionStore(db),
		TenantRetention:     tenant.NewRetentionStore(db),
		// Services
		ServiceService:                    s.serviceService,
		APIService:                        s.apiService,
		PermissionService:                 s.permissionService,
		PolicyService:                     s.policyService,
		TenantService:                     s.tenantService,
		TenantMemberService:               s.tenantMemberService,
		TenantClientBrandingReader:        newTenantClientBrandingReader(r.clientRepo, s.brandingService),
		IdentityProviderService:           s.idpService,
		ClientService:                     s.clientService,
		RoleService:                       s.roleService,
		UserService:                       s.userService,
		RegisterService:                   s.registerService,
		RegistrationContextService:        s.registrationContextService,
		LoginService:                      s.loginService,
		ProfileService:                    s.profileService,
		ProfileRepo:                       s.profileRepo,
		UserSettingService:                s.userSettingService,
		UserConsentService:                s.userConsentService,
		UserTrustedDeviceService:          s.userTrustedDeviceService,
		UserRepo:                          r.userRepo,
		InviteService:                     s.inviteService,
		ForgotPasswordService:             s.forgotPasswordService,
		ResetPasswordService:              s.resetPasswordService,
		EmailVerificationService:          s.emailVerificationService,
		MagicLinkService:                  s.magicLinkService,
		SetupService:                      s.setupService,
		RegistrationFlowService:           s.registrationFlowService,
		SecuritySettingService:            s.securitySettingService,
		IPRestrictionRuleService:          s.ipRestrictionRuleService,
		EmailTemplateService:              s.emailTemplateService,
		SMSTemplateService:                s.smsTemplateService,
		BrandingService:                   s.brandingService,
		TenantSettingService:              s.tenantSettingService,
		EmailConfigService:                s.emailConfigService,
		SMSConfigService:                  s.smsConfigService,
		WebhookEndpointService:            s.webhookEndpointService,
		AuthEventService:                  s.authEventService,
		AuthorizationService:              s.authorizationService,
		OAuthAuthorizeService:             s.oauthAuthorizeService,
		OAuthConnectionsService:           s.oauthConnectionsService,
		OAuthTokenService:                 s.oauthTokenService,
		OAuthConsentService:               s.oauthConsentService,
		OAuthPARService:                   s.oauthPARService,
		OAuthDeviceService:                s.oauthDeviceService,
		OAuthTokenExchangeService:         s.oauthTokenExchangeService,
		OAuthSessionService:               s.oauthSessionService,
		OAuthCIBAService:                  s.oauthCIBAService,
		OAuthRegisterService:              s.oauthRegisterService,
		AccountService:                    s.accountService,
		SessionService:                    s.sessionService,
		UserSessionService:                s.userSessionService,
		SMSLoginService:                   s.smsLoginService,
		MFAService:                        s.mfaService,
		WebAuthnService:                   s.webAuthnService,
		FederationService:                 s.federationService,
		IDPRepo:                           r.idpRepo,
		IDPAllowedAudienceRepo:            r.idpAllowedAudienceRepo,
		EventService:                      s.eventService,
		EventTypeService:                  s.eventTypeService,
		TenantEventTypeConfigService:      s.tenantEventTypeConfigService,
		EventRouteService:                 s.eventRouteService,
		WebhookEndpointRepo:               s.webhookEndpointRepo,
		WebhookSubscriptionHandler:        s.webhookSubscriptionHandler,
		WebhookReplayHandler:              s.webhookReplayHandler,
		IPRestrictionRuleRepo:             s.ipRestrictionRuleRepo,
		AuditLogger:                       s.auditLogger,
		AuditLogReader:                    auditlog.NewManagementAuditLogReader(r.auditLogRepo),
		DashboardService:                  dashboard.NewService(db),
		WebhookDeliveryHistoryService:     webhook.NewDeliveryHistoryService(r.deliveryHistoryRepo, r.webhookEndpointRepo),
		KeyRotationService:                s.keyRotationService,
		TokenRevocationService:            s.tokenRevocationService,
		TokenRevocationRepo:               s.tokenRevocationRepo,
		WorkloadIdentityFederationService: s.wifService,
		OAuthWorkloadExchanger:            newOAuthWorkloadIdentityExchanger(s.wifService),
		DataErasureService:                s.dataErasureService,
		AccountLinkService:                s.accountLinkService,
		OAuthDPoPNonceRepo:                r.oauthDPoPNonceRepo,
		DPoPRequirementResolver:           newOAuthDPoPRequirementResolver(db),
		TenantGateResolver:                newTenantGateResolver(db),
		TenantStatusReader:                newTenantGateResolver(db),
		CrossTenantPolicy:                 newCrossTenantPolicy(s.tenantService, s.authorizationService),
		CORSOrigins:                       s.corsOrigins,
		TenantRefs:                        s.tenantRefs,
		relay:                             s.relay,
		retrier:                           s.retrier,
		retentionRunner:                   s.retentionRunner,
		writeGate:                         s.writeGate,
		amqpClose:                         s.amqpClose,
	}, nil
}
