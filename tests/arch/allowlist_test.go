package arch

// Today's violations. Entries may only be deleted, never added.

// R2: platform packages importing a non-platform internal package (ARC-010, ARC-011).
var platformImportAllowList = []string{
	"internal/platform/cookie -> internal/shared",
	"internal/platform/email -> internal/shared",
	"internal/platform/middleware -> internal/shared",
	"internal/platform/sms -> internal/shared",
}

// R3: domain -> sibling-domain imports outside the kernel (ARC-010).
var siblingImportAllowList = []string{
	"internal/authn -> internal/branding",
	"internal/authn -> internal/notifier",
	"internal/client -> internal/branding",
	"internal/iam -> internal/tenant",
	"internal/idp -> internal/authn",
	"internal/idp -> internal/client",
	"internal/invite -> internal/branding",
	"internal/invite -> internal/client",
	"internal/mfa -> internal/notifier",
	"internal/oauth -> internal/branding",
	"internal/oauth -> internal/client",
	"internal/setup -> internal/authn",
	"internal/setup -> internal/branding",
	"internal/setup -> internal/client",
	"internal/setup -> internal/iam",
	"internal/setup -> internal/idp",
	"internal/setup -> internal/tenant",
	"internal/setup -> internal/user",
	"internal/tenant -> internal/branding",
	"internal/user -> internal/notifier",
}

// R4: tables mapped by a struct in more than one package, "table in package" (ARC-004).
var tableAllowList = []string{
	"apis in internal/client",
	"apis in internal/iam",
	"apis in internal/oauth",
	"branding in internal/branding",
	"branding in internal/client",
	"branding in internal/idp",
	"client_apis in internal/client",
	"client_apis in internal/oauth",
	"client_identity_providers in internal/authn",
	"client_identity_providers in internal/client",
	"client_identity_providers in internal/oauth",
	"client_uris in internal/client",
	"client_uris in internal/idp",
	"client_uris in internal/oauth",
	"clients in internal/authn",
	"clients in internal/client",
	"clients in internal/federation",
	"clients in internal/iam",
	"clients in internal/idp",
	"clients in internal/invite",
	"clients in internal/oauth",
	"clients in internal/user",
	"identity_providers in internal/authn",
	"identity_providers in internal/client",
	"identity_providers in internal/idp",
	"identity_providers in internal/invite",
	"identity_providers in internal/oauth",
	"identity_providers in internal/user",
	"invites in internal/authn",
	"invites in internal/invite",
	"permissions in internal/client",
	"permissions in internal/iam",
	"permissions in internal/user",
	"registration_flows in internal/idp",
	"registration_flows in internal/invite",
	"role_permissions in internal/iam",
	"role_permissions in internal/user",
	"roles in internal/authn",
	"roles in internal/client",
	"roles in internal/iam",
	"roles in internal/idp",
	"roles in internal/invite",
	"roles in internal/user",
	"services in internal/client",
	"services in internal/iam",
	"services in internal/oauth",
	"tenants in internal/authn",
	"tenants in internal/client",
	"tenants in internal/iam",
	"tenants in internal/idp",
	"tenants in internal/invite",
	"tenants in internal/oauth",
	"tenants in internal/tenant",
	"tenants in internal/user",
	"user_identities in internal/authn",
	"user_identities in internal/client",
	"user_identities in internal/iam",
	"user_identities in internal/idp",
	"user_identities in internal/oauth",
	"user_identities in internal/user",
	"user_mfa_backup_codes in internal/mfa",
	"user_mfa_backup_codes in internal/user",
	"user_roles in internal/authn",
	"user_roles in internal/iam",
	"user_roles in internal/idp",
	"user_roles in internal/user",
	"user_tokens in internal/authn",
	"user_tokens in internal/iam",
	"user_tokens in internal/user",
	"user_trusted_devices in internal/mfa",
	"user_trusted_devices in internal/user",
	"users in internal/authn",
	"users in internal/client",
	"users in internal/iam",
	"users in internal/idp",
	"users in internal/mfa",
	"users in internal/user",
}

// DAT-012: files that open a transaction without a request context.
var txWithoutContextAllowList = []string{}

// MTN-004: functions that compare a value with the root tenant's id for a
// data rule, not to decide what the caller may do.
var rootComparisonAllowList = []string{
	// A policy may carry MRN resources only when its owning tenant is root.
	"internal/iam/service_policy.go: ownerIsSystemTenant",
	// Members are sourced from the root user pool (MTN-006 changes this).
	"internal/tenant/service_member.go: CreateByUserUUID",
}

// R9: responses that put an error's text in front of the client (ARC-007).
// Both entries echo the MRN parser's complaint about the caller's own input.
var errorEchoAllowList = []string{
	"internal/iam/handler_authorization.go",
}

// DAT-012: repository methods that do not take ctx first yet.
var repoWithoutContextAllowList = []string{}

// R15: Set* methods that inject a dependency after construction (ARC-012).
var setterInjectionAllowList = []string{
	"internal/authn.magicLinkService.SetLoginCoordinator",
	"internal/authn.smsLoginService.SetMFACoordinator",
	"internal/client.ClientHandler.SetAuditLogger",
	"internal/idp.federationService.SetAccountLinkService",
	"internal/idp.federationService.SetIdentityLinkStore",
	"internal/idp.federationService.SetTokenAudienceResolver",
	"internal/mfa.MFAHandler.SetAuditLogger",
	"internal/mfa.mfaService.SetGeoResolver",
	"internal/oauth.oauthTokenService.SetClientPermissionResolver",
	"internal/oauth.oauthTokenService.SetSessionAuthContextResolver",
	"internal/oauth.oauthTokenService.SetSessionValidator",
	"internal/tenant.TenantHandler.SetClientBrandingReader",
	"internal/tenant.TenantHandler.SetSurfaceClientReader",
	"internal/tenant.TenantHandler.SetSurfaceConnectionsReader",
	"internal/user.AccountHandler.SetAuditLogger",
	"internal/user.DataErasureHandler.SetAuditLogger",
	"internal/user.ProfileHandler.SetAuditLogger",
	"internal/user.ProfileHandler.SetUserRepo",
	"internal/user.UserConsentHandler.SetAuditLogger",
	"internal/user.UserHandler.SetAuditLogger",
	"internal/user.UserHandler.SetLockoutClearer",
	"internal/user.UserSettingHandler.SetAuditLogger",
	"internal/user.UserTrustedDeviceHandler.SetAuditLogger",
	"internal/user.accountService.SetCacheInvalidator",
	"internal/user.accountService.SetRecoveryLoginIssuer",
	"internal/user.userService.SetLogoutNotifier",
}

// R15: domain constructors with a variadic optional dependency (ARC-012).
var variadicConstructorAllowList = []string{
	"internal/authevent.NewAuthEventService",
	"internal/authn.NewEmailVerificationService",
	"internal/authn.NewRegistrationService",
	"internal/authn.NewResetPasswordHandler",
	"internal/authn.NewSMSLoginService",
	"internal/authn.NewSessionService",
	"internal/branding.NewBrandingHandler",
	"internal/client.NewClientService",
	"internal/oauth.NewKeyRotationService",
	"internal/oauth.NewOAuthAuthorizeService",
	"internal/oauth.NewOAuthCIBAService",
	"internal/oauth.NewOAuthDeviceService",
	"internal/oauth.NewOAuthPARService",
	"internal/oauth.NewOAuthTokenExchangeService",
	"internal/oauth.NewOAuthTokenService",
	"internal/setup.NewSetupService",
	"internal/tenant.NewTenantSettingHandler",
	"internal/user.NewAccountService",
	"internal/user.NewProfileService",
	"internal/user.NewUserHandler",
}

// R6: handler structs that hold a repository (ARC-009).
var handlerRepositoryAllowList = []string{
	"internal/user.AccountHandler holds ProfileRepository",
	"internal/user.DataErasureHandler holds UserRepository",
	"internal/user.ProfileHandler holds UserRepository",
	"internal/user.UserConsentHandler holds UserRepository",
	"internal/user.UserTrustedDeviceHandler holds UserRepository",
	"internal/webhook.ReplayHandler holds DeliveryHistoryRepository",
	"internal/webhook.ReplayHandler holds WebhookEndpointRepository",
	"internal/webhook.SubscriptionHandler holds EventTypeRepository",
	"internal/webhook.SubscriptionHandler holds WebhookEndpointEventRepository",
	"internal/webhook.SubscriptionHandler holds WebhookEndpointRepository",
}

// R21: source files over 1000 lines (ARC-013).
var oversizedFileAllowList = []string{
	"internal/client/handler_client.go",
	"internal/client/service_client.go",
	"internal/iam/service_role.go",
	"internal/oauth/service_authorize.go",
	"internal/oauth/service_token.go",
	"internal/platform/jwt/jwt.go",
	"internal/setup/service_setup_provision.go",
	"internal/user/handler_user.go",
	"internal/user/service_account.go",
	"internal/user/service_user.go",
}

// R24: test-support files outside the four shared names (ARC-019).
var testHelperNameAllowList = []string{}

// R26: files with a comment block over 15 lines outside doc.go (ARC-021).
var longCommentAllowList = []string{
	"internal/authn/service_client.go",
	"internal/authn/service_login.go",
	"internal/authn/service_logout.go",
	"internal/client/client_matrix.go",
	"internal/client/config_mapping.go",
	"internal/client/handler_client_grpc.go",
	"internal/client/service_binding.go",
	"internal/client/service_client.go",
	"internal/client/service_client_access.go",
	"internal/client/service_client_secret.go",
	"internal/federation/service_workload_exchange.go",
	"internal/iam/grpc_helpers.go",
	"internal/iam/policy_evaluator.go",
	"internal/iam/service_policy.go",
	"internal/iam/service_role.go",
	"internal/iam/types.go",
	"internal/idp/provider_profiles.go",
	"internal/idp/service_federation_jit.go",
	"internal/oauth/api_audience.go",
	"internal/oauth/routes.go",
	"internal/oauth/scope.go",
	"internal/oauth/service_token.go",
	"internal/platform/config/control_plane.go",
	"internal/platform/config/secret_manager_vault.go",
	"internal/platform/database/migration/036_create_profile_pictures_table.go",
	"internal/platform/jwt/token_type.go",
	"internal/platform/middleware/cors.go",
	"internal/platform/middleware/dpop_binding.go",
	"internal/platform/middleware/first_party_middleware.go",
	"internal/platform/middleware/grpc_actor.go",
	"internal/platform/middleware/hosted_login_session.go",
	"internal/platform/middleware/ip_restriction.go",
	"internal/platform/middleware/rate_limit_oauth_token.go",
	"internal/platform/middleware/security_middleware.go",
	"internal/platform/middleware/tenant_status.go",
	"internal/platform/mrn/mrn.go",
	"internal/platform/security/security.go",
	"internal/secpolicy/validation_setting.go",
	"internal/server/grpc.go",
	"internal/server/grpc_permissions.go",
	"internal/setup/seeder/004_permission.go",
	"internal/setup/seeder/006_client.go",
	"internal/setup/seeder/013_control_actions.go",
	"internal/setup/service_setup_provision.go",
	"internal/shared/frontend.go",
	"internal/shared/permission_tier.go",
	"internal/user/service_account.go",
	"internal/user/service_user.go",
	"internal/user/service_user_credential.go",
}
