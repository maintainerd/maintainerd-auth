package app

import "github.com/maintainerd/maintainerd-auth/internal/server"

// ServerApplication adapts the legacy app bundle to the server package's
// transport-focused dependency bundle.
func (a *App) ServerApplication() *server.Application {
	if a == nil {
		return nil
	}

	var pinger server.DatabasePinger
	if a.DB != nil {
		if sqlDB, err := a.DB.DB(); err == nil {
			pinger = sqlDB
		}
	}

	return &server.Application{
		Database:                          pinger,
		RedisClient:                       a.RedisClient,
		Cache:                             a.Cache,
		ServiceService:                    a.ServiceService,
		APIService:                        a.APIService,
		PermissionService:                 a.PermissionService,
		PolicyService:                     a.PolicyService,
		TenantService:                     a.TenantService,
		TenantMemberService:               a.TenantMemberService,
		TenantClientBrandingReader:        a.TenantClientBrandingReader,
		IdentityProviderService:           a.IdentityProviderService,
		ClientService:                     a.ClientService,
		RoleService:                       a.RoleService,
		UserService:                       a.UserService,
		RegisterService:                   a.RegisterService,
		LoginService:                      a.LoginService,
		ProfileService:                    a.ProfileService,
		UserSettingService:                a.UserSettingService,
		UserConsentService:                a.UserConsentService,
		UserTrustedDeviceService:          a.UserTrustedDeviceService,
		UserRepo:                          a.UserRepo,
		InviteService:                     a.InviteService,
		ForgotPasswordService:             a.ForgotPasswordService,
		ResetPasswordService:              a.ResetPasswordService,
		EmailVerificationService:          a.EmailVerificationService,
		MagicLinkService:                  a.MagicLinkService,
		SetupService:                      a.SetupService,
		RegistrationFlowService:           a.RegistrationFlowService,
		RegistrationContextService:        a.RegistrationContextService,
		SecuritySettingService:            a.SecuritySettingService,
		IPRestrictionRuleService:          a.IPRestrictionRuleService,
		EmailTemplateService:              a.EmailTemplateService,
		SMSTemplateService:                a.SMSTemplateService,
		BrandingService:                   a.BrandingService,
		BrandImageService:                 a.BrandImageService,
		TenantSettingService:              a.TenantSettingService,
		EmailConfigService:                a.EmailConfigService,
		SMSConfigService:                  a.SMSConfigService,
		WebhookEndpointService:            a.WebhookEndpointService,
		AuthEventService:                  a.AuthEventService,
		AuthorizationService:              a.AuthorizationService,
		OAuthAuthorizeService:             a.OAuthAuthorizeService,
		OAuthConnectionsService:           a.OAuthConnectionsService,
		OAuthTokenService:                 a.OAuthTokenService,
		OAuthConsentService:               a.OAuthConsentService,
		OAuthPARService:                   a.OAuthPARService,
		OAuthDeviceService:                a.OAuthDeviceService,
		OAuthTokenExchangeService:         a.OAuthTokenExchangeService,
		OAuthSessionService:               a.OAuthSessionService,
		OAuthCIBAService:                  a.OAuthCIBAService,
		OAuthRegisterService:              a.OAuthRegisterService,
		AccountService:                    a.AccountService,
		SessionService:                    a.SessionService,
		UserSessionService:                a.UserSessionService,
		SMSLoginService:                   a.SMSLoginService,
		MFAService:                        a.MFAService,
		WebAuthnService:                   a.WebAuthnService,
		FederationService:                 a.FederationService,
		IDPRepo:                           a.IDPRepo,
		IDPAllowedAudienceRepo:            a.IDPAllowedAudienceRepo,
		EventTypeService:                  a.EventTypeService,
		TenantEventTypeConfigService:      a.TenantEventTypeConfigService,
		EventRouteService:                 a.EventRouteService,
		WebhookSubscriptionService:        a.WebhookSubscriptionService,
		WebhookReplayService:              a.WebhookReplayService,
		IPRestrictionRuleRepo:             a.IPRestrictionRuleRepo,
		AuditLogger:                       a.AuditLogger,
		AuditLogReader:                    a.AuditLogReader,
		DashboardService:                  a.DashboardService,
		WebhookDeliveryHistoryService:     a.WebhookDeliveryHistoryService,
		KeyRotationService:                a.KeyRotationService,
		TokenRevocationService:            a.TokenRevocationService,
		WorkloadIdentityFederationService: a.WorkloadIdentityFederationService,
		OAuthWorkloadExchanger:            a.OAuthWorkloadExchanger,
		DataErasureService:                a.DataErasureService,
		AccountLinkService:                a.AccountLinkService,
		OAuthDPoPNonceRepo:                a.OAuthDPoPNonceRepo,
		DPoPRequirementResolver:           a.DPoPRequirementResolver,
		TenantGateResolver:                a.TenantGateResolver,
		TenantStatusReader:                a.TenantStatusReader,
		CrossTenantPolicy:                 a.CrossTenantPolicy,
		CORSOrigins:                       a.CORSOrigins,
		TenantRefs:                        a.TenantRefs,
	}
}
