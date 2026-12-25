package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/email"
	"github.com/maintainerd/maintainerd-auth/internal/platform/sms"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/client"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/federation"
	"github.com/maintainerd/maintainerd-auth/internal/iam"
	"github.com/maintainerd/maintainerd-auth/internal/idp"
	"github.com/maintainerd/maintainerd-auth/internal/invite"
	"github.com/maintainerd/maintainerd-auth/internal/mfa"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cache"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/geoip"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/setup"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/tenant"
	"github.com/maintainerd/maintainerd-auth/internal/user"
	"github.com/maintainerd/maintainerd-auth/internal/webhook"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// svcs holds every service instance. Private to the app package.
type svcs struct {
	serviceService               iam.ServiceService
	apiService                   iam.APIService
	permissionService            iam.PermissionService
	tenantService                tenant.TenantService
	tenantMemberService          tenant.TenantMemberService
	idpService                   idp.IdentityProviderService
	clientService                client.ClientService
	roleService                  iam.RoleService
	userService                  user.UserService
	registerService              authn.RegisterService
	loginService                 authn.LoginService
	profileService               user.ProfileService
	profileRepo                  user.ProfileRepository
	userSettingService           user.UserSettingService
	userConsentService           user.UserConsentService
	userTrustedDeviceService     user.UserTrustedDeviceService
	inviteService                invite.InviteService
	forgotPasswordService        authn.ForgotPasswordService
	resetPasswordService         authn.ResetPasswordService
	emailVerificationService     authn.EmailVerificationService
	magicLinkService             authn.MagicLinkService
	setupService                 setup.SetupService
	registrationFlowService      idp.RegistrationFlowService
	registrationContextService   authn.RegistrationContextService
	policyService                iam.PolicyService
	securitySettingService       secpolicy.SecuritySettingService
	ipRestrictionRuleService     secpolicy.IPRestrictionRuleService
	emailTemplateService         branding.EmailTemplateService
	smsTemplateService           branding.SMSTemplateService
	brandingService              branding.BrandingService
	tenantSettingService         tenant.TenantSettingService
	emailConfigService           notifier.EmailConfigService
	smsConfigService             notifier.SMSConfigService
	webhookEndpointService       webhook.WebhookEndpointService
	authEventService             authevent.AuthEventService
	authorizationService         iam.ServiceAuthorizationService
	oauthAuthorizeService        oauth.OAuthAuthorizeService
	oauthConnectionsService      oauth.OAuthConnectionsService
	oauthTokenService            oauth.OAuthTokenService
	oauthConsentService          oauth.OAuthConsentService
	oauthPARService              oauth.OAuthPARService
	oauthDeviceService           oauth.OAuthDeviceService
	oauthTokenExchangeService    oauth.OAuthTokenExchangeService
	oauthSessionService          oauth.OAuthSessionService
	oauthCIBAService             oauth.OAuthCIBAService
	oauthRegisterService         oauth.OAuthRegisterService
	accountService               user.AccountService
	sessionService               authn.SessionService
	userSessionService           user.SessionLister
	smsLoginService              authn.SMSLoginService
	mfaService                   mfa.MFAService
	webAuthnService              mfa.WebAuthnService
	federationService            idp.FederationService
	eventService                 event.EventService
	eventTypeService             event.EventTypeService
	tenantEventTypeConfigService event.TenantEventTypeConfigService
	eventRouteService            event.EventRouteService
	writeGate                    *event.WriteGate
	corsOrigins                  middleware.CORSOriginResolver
	tenantRefs                   shared.TenantRefResolver
	amqpClose                    func()
	relay                        *event.Relay
	retrier                      *event.BackgroundRetrier
	retentionRunner              *event.RetentionRunner
	webhookEndpointRepo          webhook.WebhookEndpointRepository
	webhookSubscriptionHandler   *webhook.SubscriptionHandler
	webhookReplayHandler         *webhook.ReplayHandler
	ipRestrictionRuleRepo        secpolicy.IPRestrictionRuleRepository
	auditLogger                  auditlog.ManagementAuditLogger
	keyRotationService           oauth.KeyRotationService
	tokenRevocationService       oauth.TokenRevocationService
	tokenRevocationRepo          oauth.OAuthTokenRevocationRepository
	wifService                   federation.WorkloadIdentityFederationService
	dataErasureService           user.DataErasureService
	accountLinkService           authn.AccountLinkRequestService
}

// listenerChecker adapts webhook and event-route repos for the write gate.
type listenerChecker struct {
	webhookEndpointRepo webhook.WebhookEndpointRepository
	eventRouteRepo      event.EventRouteRepository
}

func (c *listenerChecker) HasAnyActiveListener(ctx context.Context, tenantID int64) (bool, error) {
	endpoints, err := c.webhookEndpointRepo.FindActiveByTenantID(ctx, tenantID)
	if err != nil {
		return false, err
	}
	if len(endpoints) > 0 {
		return true, nil
	}

	routes, err := c.eventRouteRepo.FindEnabledByTenantID(ctx, tenantID)
	if err != nil {
		return false, err
	}
	return len(routes) > 0, nil
}

func initServices(ctx context.Context, db *gorm.DB, r *repos, appCache *cache.Cache, redisClient *redis.Client, clk clock.Clock) (*svcs, error) {
	// The one access-token minter every login, grant and exchange flow uses (ARC-022).
	tokenMinter := jwt.Minter{Clock: clk}
	// The render-side template caches every mail and SMS sender shares; a
	// template change invalidates them (ARC-003 row 17).
	emailTemplates := email.NewTemplateCache(redisClient)
	smsTemplates := sms.NewTemplateCache(redisClient)

	// Create event infrastructure first — write gate, relay, event service
	lc := &listenerChecker{
		webhookEndpointRepo: r.webhookEndpointRepo,
		eventRouteRepo:      r.eventRouteRepo,
	}

	writeGate := event.NewWriteGate(
		r.eventTypeRepo,
		r.tenantEventTypeRepo,
		lc,
		r.eventRouteRepo,
		redisClient,
	)

	// RabbitMQ broker publisher. RABBITMQ_URL is read once by config.Init
	// through the secret provider.
	// When the variable is absent the publisher is disabled (a no-op) and
	// activates the moment RABBITMQ_URL is set — matching the "disables
	// cleanly when RabbitMQ config is absent" contract.
	amqpCfg := event.NewAMQPConfig(config.RabbitMQURL)
	amqpPublish, amqpClose, amqpErr := event.ConnectAMQP(ctx, amqpCfg)
	if amqpErr != nil {
		return nil, fmt.Errorf("init services: amqp: %w", amqpErr)
	}
	brokerPublisher := event.NewRabbitMQPublisher(amqpPublish)
	// Ecosystem mode with a broker: the platform's IAM change feed (IAM-032).
	// Standalone keeps per-tenant routes only.
	platformFeed := event.PlatformFeed(config.ControlPlaneEnabled && brokerPublisher.IsEnabled())
	writeGate.WithPlatformFeed(platformFeed)
	tenantRefResolver := newTenantRefResolver(r.tenantRepo)
	eventPublicIDs := newEventPublicIDResolver(tenantRefResolver, r.userRepo)

	deliveryAdapter := event.NewDeliveryAdapter(
		func(ctx context.Context, outbox *event.Outbox) error {
			return webhook.DeliverToWebhooks(ctx, outbox, r.webhookEndpointRepo, r.deliveryHistoryRepo, r.webhookEndpointEventRepo, eventPublicIDs)
		},
		event.NewBrokerDeliverFn(brokerPublisher, r.eventTypeRepo, r.eventRouteRepo, eventPublicIDs, platformFeed),
	)

	relay := event.NewRelay(
		r.outboxRepo,
		deliveryAdapter.DeliverWebhook,
		deliveryAdapter.DeliverBroker,
	)

	// Durable retry engine: re-attempts pending delivery_history rows driven by
	// next_retry_time, surviving process restarts. Shares the single attemptOnce
	// delivery path so state transitions and quarantine stay consistent.
	retrier := event.NewBackgroundRetrier(
		webhook.NewDeliveryRetrier(r.deliveryHistoryRepo, r.webhookEndpointRepo),
		webhook.NewRetryDeliveryFn(r.outboxRepo, r.webhookEndpointRepo, r.deliveryHistoryRepo, eventPublicIDs),
	)

	// Retention: purge published outbox rows (>7d) and delivery history (>90d).
	retentionRunner := event.NewRetentionRunner(r.outboxRepo, r.deliveryHistoryRepo)

	eventSvc := event.NewEventService(r.outboxRepo, writeGate)

	eventTypeSvc := event.NewEventTypeService(r.eventTypeRepo)

	// Management audit: every service that mutates management state records
	// through this one recorder (ARC-002).
	auditLogger := auditlog.NewManagementAuditLogger(r.auditLogRepo)
	auditRecorder, err := auditlog.NewRecorder(auditLogger)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	tenantEventTypeConfigSvc, err := event.NewTenantEventTypeConfigService(db, r.tenantEventTypeRepo, r.eventTypeRepo, writeGate, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	eventRouteSvc, err := event.NewEventRouteService(db, r.eventRouteRepo, r.eventTypeRepo, writeGate, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	brandingSvc, err := branding.NewBrandingService(r.brandingRepo, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	webhookEndpointSvc, err := webhook.NewWebhookEndpointService(r.webhookEndpointRepo, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// Webhook subscription and replay, which the REST router wires onto
	// /webhook-endpoints next to the endpoint service.
	webhookSubscriptionSvc, err := webhook.NewSubscriptionService(webhook.SubscriptionServiceDeps{
		DB: db, Endpoints: r.webhookEndpointRepo, Subscriptions: r.webhookEndpointEventRepo, EventTypes: r.eventTypeRepo, Audit: auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	webhookSubscriptionHandler := webhook.NewSubscriptionHandler(webhookSubscriptionSvc)
	webhookReplaySvc, err := webhook.NewReplayService(webhook.ReplayServiceDeps{
		Endpoints: r.webhookEndpointRepo,
		Replay:    webhook.NewReplayFn(r.outboxRepo, r.deliveryHistoryRepo, r.webhookEndpointRepo, eventPublicIDs),
		Audit:     auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	webhookReplayHandler := webhook.NewReplayHandler(webhookReplaySvc)
	keyRotationSvc, err := oauth.NewKeyRotationService(oauth.KeyRotationServiceDeps{Repo: r.signingKeyRepo, DB: db, Audit: auditRecorder})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	tenantSettingSvc, err := tenant.NewTenantSettingService(r.tenantSettingRepo, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}

	// Create authEventService — it is injected into other services that
	// need structured audit logging.
	// Auth events are persisted durably and are NOT fanned out to webhooks (they
	// are not integration events). Integration events are delivered via the
	// outbox → relay → {webhook, broker} plane wired above.
	authEventSvc := authevent.NewAuthEventService(r.authEventRepo, tenantSettingSvc)

	// oauth reads a session's auth facts and ends sessions on logout through
	// authn, which owns user_sessions (ADR-0005).
	sessionRecords := authn.NewSessionRecordService(r.userSessionRepo)
	// client and iam read the acting user through the user domain (ADR-0005).
	actors := user.NewActorService(r.userRepo)
	userRoleRepo := newUserRoleRepo(db)
	userClientRepo := newUserClientRepo(db)
	idpTenantRepo := newIDPTenantRepo(db)
	idpUserRepo := newIDPUserRepo(db)
	idpUserIdentityRepo := newIDPUserIdentityRepo(db)
	idpClientRepo := newIDPClientRepo(db)
	idpUserRoleRepo := newIDPUserRoleRepo(db)
	idpRoleRepo := newIDPRoleRepo(db)
	oauthClientRepo := newOAuthClientRepo(db)
	oauthClientURIRepo := newOAuthClientURIRepo(db)
	oauthTenantRepo := newOAuthTenantRepo(db)
	oauthUserRepo := newOAuthUserRepo(db)
	oauthUserIdentityRepo := newOAuthUserIdentityRepo(db)
	authzInvalidator := iam.NewDBAuthorizationTokenInvalidator(db, user.NewUserAccessRepository(db), appCache, appCache)
	tenantUOW := tenant.NewGormUnitOfWork(db, r.tenantRepo, r.tenantMemberRepo, tenantCascadeModels())

	// The client domain checks the APIs, permissions and roles it links to
	// through iam, which reads the role's tenant through the tenant domain
	// (ADR-0005), so these are built before it.
	tenantSvc, err := tenant.NewTenantService(tenant.TenantServiceDeps{
		TenantRepo:       r.tenantRepo,
		UOW:              tenantUOW,
		Events:           eventSvc,
		Seeder:           tenantSeederAdapter{db: db},
		CacheInvalidator: appCache,
		Audit:            auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	emailTemplateSvc, err := branding.NewEmailTemplateService(r.emailTemplateRepo, emailTemplates, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	smsTemplateSvc, err := branding.NewSMSTemplateService(r.smsTemplateRepo, smsTemplates, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	emailConfigSvc, err := notifier.NewEmailConfigService(r.emailConfigRepo, tenantSvc, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	smsConfigSvc, err := notifier.NewSMSConfigService(r.smsConfigRepo, tenantSvc, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// Every mail and SMS sender reads its delivery config from the notifier
	// domain and its templates from the branding domain through these two
	// handles; platform/email and platform/sms read no table themselves
	// (ARC-004 rows 16 and 18).
	mailer := email.NewMailer(emailConfigSvc, emailTemplateSvc, emailTemplates)
	messenger := sms.NewMessenger(smsConfigSvc, smsTemplateSvc, smsTemplates)
	roleSvc, err := iam.NewRoleService(iam.RoleServiceDeps{
		DB:                 db,
		RoleRepo:           r.roleRepo,
		PermissionRepo:     r.permissionRepo,
		RolePermissionRepo: r.rolePermissionRepo,
		// Role→policy attachment (IAM-008).
		PolicyRepo:       r.policyRepo,
		RolePolicyRepo:   r.rolePolicyRepo,
		Actors:           actors,
		Tenants:          tenantSvc,
		AuthEvents:       authEventSvc,
		EventService:     eventSvc,
		AuthzInvalidator: authzInvalidator,
		Audit:            auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	apiSvc, err := iam.NewAPIService(iam.APIServiceDeps{
		DB:               db,
		APIRepo:          r.apiRepo,
		ServiceRepo:      r.serviceRepo,
		EventService:     eventSvc,
		AuthzInvalidator: authzInvalidator,
		Audit:            auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	permissionSvc, err := iam.NewPermissionService(iam.PermissionServiceDeps{
		DB:               db,
		PermissionRepo:   r.permissionRepo,
		APIRepo:          r.apiRepo,
		RoleRepo:         r.roleRepo,
		EventService:     eventSvc,
		AuthzInvalidator: authzInvalidator,
		Audit:            auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// idpEmailDomainRepo backs the identity_provider_email_domains child table
	// (home-realm discovery + create/update domain membership).
	idpEmailDomainRepo := idp.NewIdentityProviderEmailDomainRepository(db)
	// The client and user services read providers through idp (ADR-0005), so
	// it is built before them.
	idpService, err := idp.NewIdentityProviderService(idp.IdentityProviderServiceDeps{
		DB:                  db,
		IdpRepo:             r.idpRepo,
		EmailDomainRepo:     idpEmailDomainRepo,
		AllowedAudienceRepo: r.idpAllowedAudienceRepo,
		TenantRepo:          idpTenantRepo,
		Actors:              actors,
		CacheInvalidator:    appCache,
		Audit:               auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// The IAM services record their own management audit rows (ARC-002), and
	// every collaborator is a deps field rather than a post-construction setter
	// (ARC-003).
	serviceSvc, err := iam.NewServiceService(iam.ServiceServiceDeps{
		DB:                db,
		ServiceRepo:       r.serviceRepo,
		APIRepo:           r.apiRepo,
		ServicePolicyRepo: r.servicePolicyRepo,
		PolicyRepo:        r.policyRepo,
		// Actor permissions for the "cannot grant what you do not hold" check on
		// service→policy attachment (IAM-002).
		Actors:           actors,
		AuthEvents:       authEventSvc,
		EventService:     eventSvc,
		AuthzInvalidator: authzInvalidator,
		Audit:            auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// Built before every token path: the client domain owns the API-audience
	// rule oauth, idp federation and workload identity apply.
	clientSvc, err := client.NewClientService(client.ClientServiceDeps{
		DB: db, ClientRepo: r.clientRepo, ClientURIRepo: r.clientURIRepo, Providers: idpService, Brandings: brandingSvc,
		Permissions: permissionSvc, ClientPermissionRepo: r.clientPermissionRepo, ClientAPIRepo: r.clientAPIRepo,
		ClientRoleRepo: r.clientRoleRepo, Roles: roleSvc, APIs: apiSvc, Services: serviceSvc, Actors: actors,
		Federations: r.wifRepo,
		AuthEvents:  authEventSvc, EventService: eventSvc,
		// Connection changes are authorization changes: reachability is
		// resolved through client_identity_providers, so a disabled or removed
		// connection must drop cached user contexts immediately rather than
		// staying live for the cache TTL.
		CacheInvalidator: appCache,
		Audit:            auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// Revoking a session must also revoke the OAuth refresh tokens minted from
	// it, or the session ends while a long-lived credential keeps issuing fresh
	// access tokens. The scope of each revoke is chosen by the caller:
	// RevokeBySession for an ordinary logout (one browser), RevokeByUserID only
	// for an explicit "everywhere" act or a credential change. authn and user
	// cannot import internal/oauth (a cycle), so each declares its own port and
	// this repository satisfies both.
	logoutNotifier := oauth.NewBackchannelLogoutNotifier(oauth.NewSessionParticipantRepository(db), clientSvc, newOAuthUserIdentityRepo(db))
	logoutRefreshRepo := logoutNotifyingRefreshRepo{
		OAuthRefreshTokenRepository: r.oauthRefreshTokenRepo,
		notifier:                    logoutNotifier,
	}
	refreshRevoker := logoutRefreshRepo
	sessionSvc := authn.NewSessionService(clk, r.userSessionRepo, refreshRevoker)
	// authn and mfa read and write accounts through the user domain (ADR-0005).
	signInAccounts := user.NewSignInAccountService(r.userRepo, r.userIdentityRepo)
	webAuthnSvc, err := mfa.NewWebAuthnService(db, signInAccounts, r.mfaWebAuthnCredRepo, appCache, authEventSvc, r.webauthnChallengeRepo, mailer)
	if err != nil {
		return nil, err
	}

	// Trusted-device geolocation uses a local MaxMind GeoLite2 DB (GEOIP_DB_PATH),
	// so no client IP leaves the server. Disabled (no-op) when unset/unreadable.
	var geoResolver geoip.Resolver
	if g, geoErr := geoip.New(config.GetEnvOrDefault("GEOIP_DB_PATH", "")); geoErr != nil {
		slog.WarnContext(ctx, "geoip: trusted-device geolocation disabled", "error", geoErr)
	} else {
		geoResolver = g
	}
	// Built before the login service so login can verify the MFA second step
	// (acr=2 elevation) via the MFAFactorAuthenticator interface.
	mfaSvc, err := mfa.NewMFAService(mfa.MFAServiceDeps{
		Mailer:    mailer,
		Messenger: messenger,
		DB:        db, Clock: clk, Users: signInAccounts, TOTPRepo: r.totpSecretRepo,
		WebAuthnCredRepo: r.mfaWebAuthnCredRepo, WebAuthn: webAuthnSvc, BackupCodeRepo: r.userBackupCodeRepo,
		PhoneRepo: r.mfaPhoneRepo, EmailOTPRepo: r.emailOTPRepo, SMSOTPRepo: r.smsOtpRepo,
		SecuritySettingRepo: r.securitySettingRepo, AuthEvents: authEventSvc, Minter: tokenMinter,
		Geo: geoResolver, Audit: auditRecorder,
		Sessions: authn.NewSessionElevationService(r.userSessionRepo),
	})
	if err != nil {
		return nil, err
	}
	// The public surface's host-to-tenant resolver, injected into every authn
	// service that resolves a public client (ARC-003).
	tenantResolver := tenantResolverAdapter{svc: tenantSvc}
	emailVerificationSvc := authn.NewEmailVerificationService(db, signInAccounts, newAuthnUserTokenRepoAdapter(r.userTokenRepo), newAuthnClientRepoAdapter(r.clientRepo), tenantResolver, r.emailTemplateRepo, mailer, newAuthnUserIdentityRepoAdapter(r.userIdentityRepo), appCache, r.securitySettingRepo)
	// The user service's session-admin operations (list/revoke) must read the
	// canonical user_sessions store (owned by authn), not the legacy user_tokens
	// session rows the login flow no longer writes. Wrap the token repo so its
	// session methods are backed by user_sessions while token methods are unchanged.
	userSessionRepo := authn.NewUserSessionRepository(db)
	userSessionTokenRepo := newUserSessionBackedTokenRepo(r.userTokenRepo, userSessionRepo)

	federationSvc, err := idp.NewFederationService(idp.FederationServiceDeps{
		Mailer:              mailer,
		DB:                  db,
		UserRepo:            idpUserRepo,
		UserIdentityRepo:    idpUserIdentityRepo,
		IdpRepo:             r.idpRepo,
		EmailDomainRepo:     idpEmailDomainRepo,
		ClientRepo:          idpClientRepo,
		UserRoleRepo:        idpUserRoleRepo,
		RoleRepo:            idpRoleRepo,
		AuthEventService:    authEventSvc,
		EventService:        eventSvc,
		SecuritySettingRepo: r.securitySettingRepo,
		SAMLStore:           appCache,
		Minter:              tokenMinter,
		SessionService:      sessionSvc,
		BrokeredSessions:    sessionRecords,
		Audit:               auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	userSvc, err := user.NewUserService(user.UserServiceDeps{
		Mailer: mailer,
		DB:     db, UserRepo: r.userRepo, UserIdentityRepo: r.userIdentityRepo, UserRoleRepo: r.userRoleRepo,
		RoleRepo: userRoleRepo, Tenants: tenantSvc, Providers: idpService, ClientRepo: userClientRepo,
		CacheInvalidator: appCache, UserTokenRepo: userSessionTokenRepo, SecuritySettingRepo: r.securitySettingRepo,
		PasswordHistoryRepo: r.userPasswordHistoryRepo, AuthEvents: authEventSvc, EventService: eventSvc,
		LockoutClearer: r.userLockoutRepo, IdentityUnlinker: federationSvc, Audit: auditRecorder,
		// Plain refresh repository: the user service sends the back-channel
		// logout itself (SetLogoutNotifier below), before revoking.
		Sessions: sessionRecords, RefreshTokens: r.oauthRefreshTokenRepo, Factors: mfaSvc,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// Admin disable, delete, password reset and erasure revoke inside their own
	// transaction, so they tell the relying parties directly (OAU-021).
	userSvc.SetLogoutNotifier(logoutNotifier)
	// Account linking parks its in-flight state in the OAuth broker-session
	// table, discriminated by purpose. idp cannot import oauth, so the adapter
	// is supplied here.
	federationSvc.SetIdentityLinkStore(identityLinkStoreAdapter{sessions: oauth.NewOAuthBrokerSessionRepository(db)})
	federationSvc.SetTokenAudienceResolver(idpTokenAudienceResolver{AudienceRule: oauth.AudienceRule{Audiences: clientSvc}, UserAudiencePermissions: clientSvc})

	registrationFlowService, err := idp.NewRegistrationFlowService(idp.RegistrationFlowServiceDeps{
		DB:                       db,
		RegistrationFlowRepo:     r.registrationFlowRepo,
		RegistrationFlowRoleRepo: r.registrationFlowRoleRepo,
		RoleRepo:                 idpRoleRepo,
		ClientRepo:               idpClientRepo,
		Actors:                   actors,
		UserRoleRepo:             idpUserRoleRepo,
		InviteCounter:            r.inviteRepo,
		RolePermissionReader:     roleSvc,
		Audit:                    auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	inviteService, err := invite.NewInviteService(invite.InviteServiceDeps{
		DB:                db,
		InviteRepo:        r.inviteRepo,
		Clients:           clientSvc,
		EmailTemplateRepo: r.emailTemplateRepo,
		RegistrationFlows: registrationFlowService,
		Roles:             userSvc,
		Users:             userSvc,
		Tenants:           tenantSvc,
		TTL:               time.Duration(config.InviteTTLHours) * time.Hour,
		Audit:             auditRecorder,
		Mailer:            mailer,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	tenantMemberSvc, err := tenant.NewTenantMemberService(tenant.TenantMemberServiceDeps{
		MemberRepo:  r.tenantMemberRepo,
		Users:       newTenantUserReader(r.userRepo),
		TenantRepo:  r.tenantRepo,
		UOW:         tenantUOW,
		Events:      eventSvc,
		Provisioner: userSvc,
		OwnerRoles:  tenantOwnerRoles{db: db},
		Inviter:     tenantMemberInviter{inviteService},
		Notify: func(ctx context.Context, tenantID int64, to, change string) {
			email.SendSecurityNotice(ctx, mailer, tenantID, to, change)
		},
		AccessInvalidator: authzInvalidator,
		Audit:             auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}

	tokenRevocationSvc := oauth.NewTokenRevocationService(r.tokenRevocationRepo)
	loginSvc, err := authn.NewLoginService(authn.LoginServiceDeps{
		DB:                  db,
		Clock:               clk,
		ClientRepo:          newAuthnClientRepoAdapter(r.clientRepo),
		Tenants:             tenantResolver,
		UserRepo:            signInAccounts,
		UserTokenRepo:       newAuthnUserTokenRepoAdapter(r.userTokenRepo),
		UserIdentityRepo:    newAuthnUserIdentityRepoAdapter(r.userIdentityRepo),
		AuthEventService:    authEventSvc,
		SessionService:      sessionSvc,
		SecuritySettingRepo: r.securitySettingRepo,
		// Verifies the login MFA second step (acr=2).
		MFAAuthenticator: mfaSvc,
		JTIDenylist:      appCache,
		LockoutRepo:      r.userLockoutRepo,
		TokenRevoker:     tokenRevocationSvc,
		Minter:           tokenMinter,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}

	wifService, err := federation.NewWorkloadIdentityFederationService(federation.WorkloadIdentityFederationDeps{
		Clients:  clientSvc,
		Services: serviceSvc,
		// The acting admin's permissions bound the scopes a federation may grant (IAM-044).
		Actors:          actors,
		Repo:            r.wifRepo,
		ExchangeAuditor: newFederationExchangeAuditor(r.tokenExchangeRepo),
		// The one audience rule, owned by the client domain (oauth.VerifyClientAudience).
		Audiences: oauth.AudienceRule{Audiences: clientSvc},
		Perms:     clientSvc,
		// The tenant session policy bounds workload-token lifetime (IAM-018).
		Lifetime: federationAccessTokenLifetime{repo: r.securitySettingRepo},
		Minter:   tokenMinter,
		Audit:    auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}

	policySvc, err := iam.NewPolicyService(iam.PolicyServiceDeps{
		DB:               db,
		PolicyRepo:       r.policyRepo,
		ServiceRepo:      r.serviceRepo,
		APIRepo:          r.apiRepo,
		EventService:     eventSvc,
		AuthEvents:       authEventSvc,
		AuthzInvalidator: authzInvalidator,
		// Every Update snapshots the before-state; it also powers the read
		// endpoints in PolicyHistoryHandler.
		History: r.policyVersionHistoryRepo,
		// The MRN tenant boundary: a regular tenant may only carry MRN resources
		// scoped to its own tenant segment; "*", platform scope and other
		// tenants' literals are reserved for the system tenant. Without it
		// MRN-bearing policies are refused outright (fail closed).
		TenantDirectory: tenantSvc,
		// Actor permissions for the containment check on attached-policy edits
		// (IAM-002), including role attachments (IAM-008).
		Actors:         actors,
		RolePolicyRepo: r.rolePolicyRepo,
		Audit:          auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	userSettingSvc, err := user.NewUserSettingService(db, r.userSettingRepo, r.userRepo, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	profileSvc, err := user.NewProfileService(db, r.profileRepo, r.userRepo, auditRecorder, user.WithProfilePictureRepository(r.profilePictureRepo))
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	accountSvc, err := user.NewAccountService(user.AccountServiceDeps{
		Mailer:    mailer,
		Messenger: messenger,
		DB:        db, UserRepo: r.userRepo, UserTokenRepo: r.userTokenRepo, ProfileRepo: r.profileRepo,
		UserSettingRepo: r.userSettingRepo, ClientRepo: userClientRepo,
		BackupCodes: mfaSvc, UserIdentityRepo: r.userIdentityRepo, Providers: idpService,
		AuthEvents: authEventSvc, SecuritySettingRepo: r.securitySettingRepo, SMSOTPRepo: r.smsOtpRepo,
		PasswordHistoryRepo: r.userPasswordHistoryRepo, Anonymizer: userSvc, ErasureRepo: r.dataErasureRequestRepo,
		SessionRepo: userSessionRepo, RefreshRevoker: refreshRevoker,
		Sessions: sessionSvc, Audit: auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	userConsentSvc, err := user.NewUserConsentService(r.userConsentRepo, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	userTrustedDeviceSvc, err := user.NewUserTrustedDeviceService(r.userTrustedDeviceRepo, auditRecorder)
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	dataErasureSvc, err := user.NewDataErasureService(user.DataErasureServiceDeps{
		Mailer: mailer,
		Repo:   r.dataErasureRequestRepo, Anonymizer: userSvc, Events: authEventSvc, Audit: auditRecorder,
	})
	if err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}
	// One replay check for every endpoint that authenticates a client, so a
	// client assertion (RFC 7523 §3) is single-use across endpoints and replicas.
	assertionReplay := oauth.NewClientAssertionReplay(appCache)

	s := &svcs{
		// Let CORS honour the `cors_origin_uri` entries operators register against
		// their OAuth clients. Without this a third-party SPA on its own domain
		// cannot POST to /oauth/token, so authorization-code + PKCE dies at the
		// exchange even though the code is valid — and registering the origin in
		// the admin console has no effect.
		corsOrigins: client.NewCORSOriginResolver(db),
		// Tokens carry the tenant's opaque UUID in the `tenant_id` claim (never the
		// internal PK); the server installs this on every request so the mint layer
		// stamps the UUID and the JWT parse layer resolves it back (ARC-003).
		tenantRefs:          tenantRefResolver,
		serviceService:      serviceSvc,
		apiService:          apiSvc,
		permissionService:   permissionSvc,
		tenantService:       tenantSvc,
		tenantMemberService: tenantMemberSvc,
		idpService:          idpService,
		clientService:       clientSvc,
		roleService:         roleSvc,
		userService:         userSvc,
		registerService: authn.NewRegistrationService(db, newAuthnClientRepoAdapter(r.clientRepo), tenantResolver, signInAccounts, newAuthnUserRoleRepoAdapter(r.userRoleRepo), newAuthnUserTokenRepoAdapter(r.userTokenRepo), newAuthnUserIdentityRepoAdapter(r.userIdentityRepo), newAuthnRoleRepoAdapter(r.roleRepo), newAuthnInviteRepoAdapter(r.inviteRepo), r.securitySettingRepo, r.userPasswordHistoryRepo, newAuthnRegistrationFlowRoleRepoAdapter(r.registrationFlowRepo, registrationFlowService, roleSvc), tokenMinter,
			authn.WithEmailVerificationService(emailVerificationSvc),
			// The owner of an address that signs up again is mailed, not told 409 (AUN-027).
			authn.WithRegisterMailer(mailer),
			authn.WithConsentRecorder(userConsentSvc),
			// An accepted membership invite joins its tenant (MTN-006).
			authn.WithTenantMembershipJoiner(tenantMemberSvc),
			// Registration signs the user in, so it gets the same session
			// handling as login — without this a registered user has no
			// user_sessions row and sits outside the whole session layer.
			authn.WithRegisterSessionService(sessionSvc),
		),
		loginService:             loginSvc,
		sessionService:           sessionSvc,
		profileService:           profileSvc,
		profileRepo:              r.profileRepo,
		userSettingService:       userSettingSvc,
		userConsentService:       userConsentSvc,
		userTrustedDeviceService: userTrustedDeviceSvc,
		inviteService:            inviteService,
		forgotPasswordService:    authn.NewForgotPasswordService(authn.ForgotPasswordServiceDeps{DB: db, UserRepo: signInAccounts, UserTokenRepo: newAuthnUserTokenRepoAdapter(r.userTokenRepo), ClientRepo: newAuthnClientRepoAdapter(r.clientRepo), Tenants: tenantResolver, EmailTemplateRepo: r.emailTemplateRepo, Mailer: mailer}),
		resetPasswordService: authn.NewResetPasswordService(authn.ResetPasswordServiceDeps{
			Mailer:              mailer,
			DB:                  db,
			Clock:               clk,
			UserRepo:            signInAccounts,
			UserTokenRepo:       newAuthnUserTokenRepoAdapter(r.userTokenRepo),
			ClientRepo:          newAuthnClientRepoAdapter(r.clientRepo),
			Tenants:             tenantResolver,
			SecuritySettingRepo: r.securitySettingRepo,
			PasswordHistoryRepo: r.userPasswordHistoryRepo,
			SessionRepo:         userSessionRepo,
			RefreshRevoker:      refreshRevoker,
			TrustedDevices:      mfaSvc,
			LockoutRepo:         r.userLockoutRepo,
		}),
		emailVerificationService: emailVerificationSvc,
		magicLinkService:         authn.NewMagicLinkService(db, signInAccounts, newAuthnUserTokenRepoAdapter(r.userTokenRepo), newAuthnClientRepoAdapter(r.clientRepo), tenantResolver, newAuthnUserIdentityRepoAdapter(r.userIdentityRepo), r.emailTemplateRepo, tokenMinter, mailer),
		setupService: setup.NewSetupService(db, r.userRepo, r.tenantRepo, r.tenantMemberRepo, r.clientRepo, r.roleRepo, r.userRoleRepo, r.userIdentityRepo, r.profileRepo,
			setup.ControlRegistrationDeps{
				ServiceRepo:        r.serviceRepo,
				PolicyRepo:         r.policyRepo,
				ServicePolicyRepo:  r.servicePolicyRepo,
				APIRepo:            r.apiRepo,
				PermissionRepo:     r.permissionRepo,
				RolePermissionRepo: r.rolePermissionRepo,
				ClientURIRepo:      r.clientURIRepo,
			},
		),
		registrationContextService: authn.NewRegistrationContextService(
			newAuthnClientRepoAdapter(r.clientRepo),
			tenantResolver,
			newAuthnRegistrationFlowRoleRepoAdapter(r.registrationFlowRepo, registrationFlowService, roleSvc),
			r.securitySettingRepo,
		),
		registrationFlowService:  registrationFlowService,
		policyService:            policySvc,
		securitySettingService:   secpolicy.NewSecuritySettingService(db, r.securitySettingRepo, r.securitySettingsAuditRepo),
		ipRestrictionRuleService: secpolicy.NewIPRestrictionRuleService(db, r.ipRestrictionRuleRepo),
		emailTemplateService:     emailTemplateSvc,
		smsTemplateService:       smsTemplateSvc,
		brandingService:          brandingSvc,
		tenantSettingService:     tenantSettingSvc,
		emailConfigService:       emailConfigSvc,
		smsConfigService:         smsConfigSvc,
		webhookEndpointService:   webhookEndpointSvc,
		authEventService:         authEventSvc,
		authorizationService:     iam.NewServiceAuthorizationService(r.serviceRepo, r.servicePolicyRepo, r.rolePolicyRepo, appCache, config.PDPPolicyCacheTTL),
		oauthAuthorizeService: oauth.NewOAuthAuthorizeService(db, clk, oauthClientRepo, clientSvc, oauthClientURIRepo, r.oauthAuthCodeRepo, r.oauthConsentGrantRepo, r.oauthConsentChallengeRepo, authEventSvc, oauth.NewOAuthAuthorizeRequestRepository(db), tenantResolver, sessionRecords, registrationFlowService, oauth.BrokerDeps{
			// The broker flow (idp_hint → upstream provider) resolves providers and
			// users through the federation service without importing idp.
			Providers: &oauthBrokerProviderResolver{federation: federationSvc},
			SAML:      federationSvc,
			Callbacks: &oauthBrokerCallbackResolver{federation: federationSvc},
			// A tenant or client that requires MFA gets the login MFA step after a
			// federated sign-in (OAU-006).
			MFA: &oauthBrokerMFAChallenger{login: loginSvc},
			// BrokerResume validates confirmed account-link tokens.
			AccountLinks: &accountLinkVerifierAdapter{repo: r.accountLinkRequestRepo},
		}, r.securitySettingRepo),
		oauthConnectionsService: oauth.NewOAuthConnectionsService(db, oauthClientRepo, r.securitySettingRepo, branding.NewClientBrandingResolver(db)),
		oauthTokenService:       oauth.NewOAuthTokenService(db, clk, oauthClientRepo, clientSvc, r.oauthAuthCodeRepo, r.oauthRefreshTokenRepo, oauthUserRepo, oauthUserIdentityRepo, authEventSvc, appCache, tokenRevocationSvc, tokenMinter, assertionReplay, r.securitySettingRepo),
		oauthConsentService:     oauth.NewOAuthConsentService(r.oauthConsentGrantRepo, r.oauthRefreshTokenRepo, authEventSvc),
		oauthPARService:         oauth.NewOAuthPARService(db, clk, oauthClientRepo, clientSvc, oauthClientURIRepo, r.oauthPARRequestRepo, authEventSvc, assertionReplay, r.securitySettingRepo),
		oauthDeviceService:      oauth.NewOAuthDeviceService(db, clk, oauthClientRepo, clientSvc, r.oauthDeviceCodeRepo, oauthUserRepo, oauthUserIdentityRepo, r.oauthRefreshTokenRepo, authEventSvc, tokenMinter, assertionReplay, mailer, r.securitySettingRepo),
		oauthTokenExchangeService: oauth.NewOAuthTokenExchangeService(db, oauthClientRepo, clientSvc, oauthUserRepo, authEventSvc, r.tokenExchangeRepo,
			// RFC 8693 with subject_issuer: an upstream IdP's token exchanged at
			// /oauth/token (IDP-029).
			&oauthUpstreamTokenExchanger{federation: federationSvc}, tokenMinter, assertionReplay, r.securitySettingRepo),
		oauthSessionService: oauth.NewOAuthSessionService(oauth.OAuthSessionServiceDeps{
			DB: db, ClientRepo: oauthClientRepo, UserRepo: oauthUserRepo, RefreshTokenRepo: logoutRefreshRepo, AuthEventService: authEventSvc,
			// OIDC Back-Channel Logout §2.6: a logout token's jti is single-use
			// across replicas, held in the store access-token revocation uses.
			ReplayStore: appCache,
			Sessions:    sessionRecords,
			Tenants:     tenantResolver,
		}),
		oauthCIBAService:             oauth.NewOAuthCIBAService(db, clk, oauthClientRepo, clientSvc, r.oauthCIBARequestRepo, oauthUserRepo, oauthUserIdentityRepo, r.oauthRefreshTokenRepo, authEventSvc, tokenMinter, assertionReplay, mailer, r.securitySettingRepo),
		oauthRegisterService:         oauth.NewOAuthRegisterService(db, oauthClientRepo, oauthClientURIRepo, oauthTenantRepo, authEventSvc),
		accountService:               accountSvc,
		userSessionService:           userSessionLister{sessionService: sessionSvc},
		smsLoginService:              authn.NewSMSLoginService(db, signInAccounts, r.smsOtpRepo, newAuthnClientRepoAdapter(r.clientRepo), tenantResolver, newAuthnUserIdentityRepoAdapter(r.userIdentityRepo), authEventSvc, tokenMinter, messenger, sessionSvc, r.securitySettingRepo),
		mfaService:                   mfaSvc,
		webAuthnService:              webAuthnSvc,
		federationService:            federationSvc,
		eventService:                 eventSvc,
		eventTypeService:             eventTypeSvc,
		tenantEventTypeConfigService: tenantEventTypeConfigSvc,
		eventRouteService:            eventRouteSvc,
		writeGate:                    writeGate,
		amqpClose:                    amqpClose,
		relay:                        relay,
		retrier:                      retrier,
		retentionRunner:              retentionRunner,
		webhookEndpointRepo:          r.webhookEndpointRepo,
		webhookSubscriptionHandler:   webhookSubscriptionHandler,
		webhookReplayHandler:         webhookReplayHandler,
		ipRestrictionRuleRepo:        r.ipRestrictionRuleRepo,
		auditLogger:                  auditLogger,
		// db is what makes Rotate work: without it the service is JWKS-serving only
		// and the operator-triggered rotation endpoint returns "no database handle".
		keyRotationService:     keyRotationSvc,
		tokenRevocationService: tokenRevocationSvc,
		tokenRevocationRepo:    r.tokenRevocationRepo,
		wifService:             wifService,
		// The erasure service emails the subject of an admin-requested erasure (IDP-019).
		dataErasureService: dataErasureSvc,
		accountLinkService: authn.NewAccountLinkRequestService(r.accountLinkRequestRepo, signInAccounts, newAccountLinkIdentityLinker(r.userIdentityRepo, signInAccounts, mailer)),
	}
	// Inject the account-link service so the federation provisioning path can
	// create a confirmation request on email collision instead of silently merging.
	s.federationService.SetAccountLinkService(s.accountLinkService)

	// M2M token permissions are the client domain's (client_permissions, client_roles).
	s.oauthTokenService.SetClientPermissionResolver(s.clientService)
	// Magic-link possession is the first factor; delegate MFA policy decisions
	// and policy-aware session issuance to the normal login service.
	s.magicLinkService.SetLoginCoordinator(s.loginService)
	// SMS OTP is likewise a single first factor — route it through the same login
	// service so mode=enforced is honored on SMS login instead of being bypassed.
	s.smsLoginService.SetMFACoordinator(s.loginService)
	// Wire the account-lockout notification hook so the event system is notified.
	security.OnAccountLockout = func(ctx context.Context, tenantID int64, identifier string) {
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			IPAddress:   middleware.ClientIPFromContext(ctx),
			UserAgent:   ptr.PtrOrNil(middleware.UserAgentFromContext(ctx)),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeLoginLock,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr("Account locked due to too many failed login attempts: " + identifier),
		})
	}
	// Route threat signals into the auth-event system so new_device_notification
	// and impossible_travel actually notify (fan out to webhooks) instead of only
	// writing a local log line. Both are gated by their tenant config toggles in
	// the threat engine before these fire.
	security.OnNewDeviceLogin = func(ctx context.Context, tenantID, userID int64, ip, userAgent string) {
		uid := userID
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &uid,
			IPAddress:   ip,
			UserAgent:   ptr.PtrOrNil(userAgent),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeNewDevice,
			Severity:    authevent.AuthEventSeverityInfo,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr("Sign-in from a new device"),
		})
	}
	security.OnImpossibleTravel = func(ctx context.Context, tenantID, userID int64, ip, userAgent string) {
		uid := userID
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &uid,
			IPAddress:   ip,
			UserAgent:   ptr.PtrOrNil(userAgent),
			Category:    authevent.AuthEventCategoryAuthn,
			EventType:   authevent.AuthEventTypeImpossibleTravel,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultSuccess,
			Description: ptr.Ptr("Rapid sign-in from a different location"),
		})
	}
	// Durable AUTHZ/failure record for an authenticated-but-unauthorized request
	// (NIST AU-2 / PCI 10.2.4). Fired by PermissionMiddleware on a 403; the denial
	// is also always metered (security_denials_total) for alerting.
	middleware.OnAccessDenied = func(ctx context.Context, tenantID, actorUserID int64, ip string, requiredPermissions []string) {
		uid := actorUserID
		s.authEventService.Log(ctx, authevent.AuthEventInput{
			TenantID:    tenantID,
			ActorUserID: &uid,
			IPAddress:   ip,
			Category:    authevent.AuthEventCategoryAuthz,
			EventType:   authevent.AuthEventTypeAuthzFail,
			Severity:    authevent.AuthEventSeverityWarn,
			Result:      authevent.AuthEventResultFailure,
			Description: ptr.Ptr(fmt.Sprintf("Access denied: missing one of required permissions %v", requiredPermissions)),
		})
	}
	// Backup-code recovery completes a login, so its token has to be bound to a
	// real session — otherwise it cannot be revoked and the session middleware
	// rejects it on the next request.
	s.accountService.SetRecoveryLoginIssuer(recoveryLoginAdapter{login: s.loginService})
	s.accountService.SetCacheInvalidator(appCache)

	// Without this the OAuth token service falls back to a hardcoded
	// amr=["pwd"] / acr=1, so a user who just completed TOTP or a passkey gets a
	// token asserting a password login and is re-challenged by every step-up
	// route immediately after authenticating.
	s.oauthTokenService.SetSessionAuthContextResolver(sessionRecords)
	s.oauthTokenService.SetSessionValidator(s.sessionService)

	return s, nil
}

func tenantCascadeModels() []any {
	return []any{
		&oauth.OAuthCIBARequest{},
		&oauth.OAuthDeviceCode{},
		&oauth.OAuthPARRequest{},
		&oauth.OAuthConsentChallenge{},
		&oauth.OAuthConsentGrant{},
		&oauth.OAuthRefreshToken{},
		&oauth.OAuthAuthorizationCode{},

		&webhook.WebhookEndpoint{},
		&webhook.DeliveryHistory{},
		&notifier.SMSConfig{},
		&notifier.EmailConfig{},
		&branding.SMSTemplate{},
		&branding.EmailTemplate{},
		&branding.Branding{},

		&secpolicy.SecuritySettingsAudit{},
		&secpolicy.IPRestrictionRule{},
		&secpolicy.SecuritySetting{},

		&invite.Invite{},
		&idp.RegistrationFlow{},
		&idp.IdentityProvider{},

		&client.ClientURI{},
		&client.Client{},

		&iam.Permission{},
		&iam.API{},
		&iam.Policy{},
		&iam.Role{},
		&iam.Service{},

		&user.UserIdentity{},

		&tenant.TenantSetting{},
		&tenant.TenantMember{},
	}
}
