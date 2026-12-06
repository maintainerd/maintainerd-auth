package arch

// ARC-016 allow-lists added with the R5, R8, R22 and R25 tests. Today's
// violations; entries may only be deleted, never added.

// R5: code outside its file role (ARC-019).
var fileRoleAllowList = []string{
	"internal/authn/handler_account_link.go: DTO AccountLinkConfirmResponseDTO",         // ARC-019
	"internal/authn/handler_account_link.go: DTO AccountLinkDescriptionDTO",             // ARC-019
	"internal/authn/password_check.go: DTO PasswordCheckRequestDTO",                     // ARC-019
	"internal/authn/password_check.go: DTO PasswordCheckResultDTO",                      // ARC-019
	"internal/authn/password_check.go: PasswordCheckRequestDTO.Validate",                // ARC-019
	"internal/authn/password_check.go: handler method LoginHandler.PasswordCheckPublic", // ARC-019
	"internal/client/handler_client_role.go: ClientRoleAssignRequestDTO.Validate",       // ARC-019
	"internal/client/handler_client_role.go: DTO ClientRoleAssignRequestDTO",            // ARC-019
	"internal/client/handler_client_role.go: DTO ClientRoleResponseDTO",                 // ARC-019
	"internal/event/handler_config.go: DTO eventTypeResponseDTO",                        // ARC-019
	"internal/event/handler_config.go: DTO tenantEventTypeRequestDTO",                   // ARC-019
	"internal/federation/foundation.go: logic in derefString",                           // ARC-019
	"internal/iam/handler_policy_history.go: DTO PolicyHistoryDetailResponseDTO",        // ARC-019
	"internal/iam/handler_policy_history.go: DTO PolicyHistoryResponseDTO",              // ARC-019
	"internal/idp/deps.go: logic in ValidateTenantAccess",                               // ARC-019
	"internal/idp/deps.go: logic in toTenantServiceDataResult",                          // ARC-019
	"internal/idp/handler_federation.go: DTO completeIdentityLinkRequestDTO",            // ARC-019
	"internal/idp/handler_federation.go: DTO startIdentityLinkRequestDTO",               // ARC-019
	"internal/oauth/deps.go: logic in Client.BeforeCreate",                              // ARC-019
	"internal/oauth/deps.go: logic in ClientIdentityProvider.BeforeCreate",              // ARC-019
	"internal/oauth/deps.go: logic in ClientURI.BeforeCreate",                           // ARC-019
	"internal/oauth/handler_authorize.go: DTO ContinueAuthorizeRequestDTO",              // ARC-019
	"internal/oauth/handler_callback.go: DTO BrokerResumeResponseDTO",                   // ARC-019
	"internal/oauth/service_authorize.go: DTO BrokerResumeRequestDTO",                   // ARC-019
	"internal/oauth/service_signing_key.go: DTO SigningKeyResponseDTO",                  // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureConsoleClientRequestDTO",      // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureConsoleClientResponseDTO",     // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureControlClientRequestDTO",      // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureControlClientResponseDTO",     // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureResourceAPIPermissionDTO",     // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureResourceAPIRequestDTO",        // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureResourceAPIResponseDTO",       // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureRoleRequestDTO",               // ARC-019
	"internal/setup/service_setup_provision.go: DTO EnsureRoleResponseDTO",              // ARC-019
	"internal/user/handler_account.go: DTO AccountProfileDTO",                           // ARC-019
	"internal/user/handler_account.go: DTO AccountResponseDTO",                          // ARC-019
	"internal/user/handler_account.go: DTO AccountTenantDTO",                            // ARC-019
	"internal/user/handler_data_erasure.go: DTO ErasureRequestDTO",                      // ARC-019
	"internal/user/handler_data_erasure.go: DTO ErasureResponseDTO",                     // ARC-019
	"internal/user/handler_data_erasure.go: ErasureRequestDTO.Validate",                 // ARC-019
	"internal/user/handler_user_consent.go: DTO RecordConsentRequestDTO",                // ARC-019
	"internal/user/handler_user_consent.go: DTO UserConsentResponseDTO",                 // ARC-019
	"internal/user/handler_user_consent.go: DTO WithdrawConsentRequestDTO",              // ARC-019
	"internal/user/handler_user_consent.go: RecordConsentRequestDTO.Validate",           // ARC-019
	"internal/user/handler_user_trusted_device.go: DTO UserTrustedDeviceResponseDTO",    // ARC-019
	"internal/user/service_user_membership.go: DTO MembershipCandidateDTO",              // ARC-019
	"internal/webhook/handler_replay.go: DTO replayRequestDTO",                          // ARC-019
	"internal/webhook/handler_subscription.go: DTO subscriptionDTO",                     // ARC-019
	"internal/webhook/handler_subscription.go: DTO subscriptionRequestDTO",              // ARC-019
}

// R8: repository methods that use their handle without binding ctx (ARC-008).
var repoUnboundHandleAllowList = []string{}

// R25: functions above cyclomatic complexity 5 in coverage-ignored wiring (ARC-011).
var wiringComplexityAllowList = []string{
	"cmd/server/bootstrap.go: run",                                                                 // ARC-011
	"cmd/server/workers.go: startBackgroundWorkers",                                                // ARC-011
	"internal/app/adapters_cross_tenant.go: crossTenantPolicy.AllowOnTenant",                       // ARC-011
	"internal/app/adapters_event_public_ids.go: eventPublicIDResolver.UserUUIDByID",                // ARC-011
	"internal/app/adapters_identity_link.go: identityLinkStoreAdapter.FindByState",                 // ARC-011
	"internal/app/adapters_oauth_client_perms.go: clientPermissionResolver.ResolvePermissions",     // ARC-011
	"internal/app/adapters_tenant_branding.go: tenantClientBrandingReader.GetPublicClientBranding", // ARC-011
	"internal/app/services.go: initServices",                                                       // ARC-011
}

// R22: functions unreachable from cmd/server (ARC-018).
var deadcodeAllowList = []string{
	"internal/idp/deps.go: Branding.TableName",                                           // ARC-018
	"internal/oauth/service_authorize.go: oauthAuthorizeService.findClientByIdentifier",  // ARC-018
	"internal/oauth/service_token.go: buildIDTokenParams",                                // ARC-018
	"internal/platform/cache/cache.go: FormatKey",                                        // ARC-018
	"internal/platform/cache/cache.go: NopJTIDenylister.DenyJTI",                         // ARC-018
	"internal/platform/cache/cache.go: NopJTIDenylister.IsJTIDenied",                     // ARC-018
	"internal/platform/cache/cache.go: UserContextKeyFor",                                // ARC-018
	"internal/platform/clock/clock.go: Fake.Advance",                                     // ARC-018
	"internal/platform/clock/clock.go: Fake.Now",                                         // ARC-018
	"internal/platform/clock/clock.go: Fake.Set",                                         // ARC-018
	"internal/platform/clock/clock.go: NewFake",                                          // ARC-018
	"internal/platform/config/config.go: GetConfig",                                      // ARC-018
	"internal/platform/crypto/encrypt.go: EncryptString",                                 // ARC-018
	"internal/platform/jwt/jwt.go: GenerateAccessToken",                                  // ARC-018
	"internal/platform/jwt/jwt.go: GenerateAccessTokenWithContext",                       // ARC-018
	"internal/platform/jwt/jwt.go: GenerateAccessTokenWithOptions",                       // ARC-018
	"internal/platform/jwt/jwt.go: GenerateStepUpChallengeToken",                         // ARC-018
	"internal/platform/jwt/jwt.go: ResetJTIChecker",                                      // ARC-018
	"internal/platform/jwt/jwt.go: ResetJWTKeys",                                         // ARC-018
	"internal/platform/jwt/jwt.go: RotateKeys",                                           // ARC-018
	"internal/platform/jwt/jwt.go: activeSigningKeyForTest",                              // ARC-018
	"internal/platform/jwt/jwt.go: keyStore.reset",                                       // ARC-018
	"internal/platform/jwt/jwt.go: keyStore.rotate",                                      // ARC-018
	"internal/platform/jwt/token_type.go: ValidateAccessToken",                           // ARC-018
	"internal/platform/middleware/cross_tenant.go: FixedCrossTenantPolicy.AllowOnTenant", // ARC-018
	"internal/platform/middleware/cross_tenant.go: FixedCrossTenantPolicy.RootTenantID",  // ARC-018
	"internal/platform/middleware/jwt_middleware.go: WithJWTClaims",                      // ARC-018
	"internal/platform/middleware/request_tenant.go: ResolveRequestTenant",               // ARC-018
	"internal/platform/security/outbound.go: IsDisallowedOutboundIP",                     // ARC-018
	"internal/platform/security/password_policy.go: ValidatePasswordPolicy",              // ARC-018
	"internal/platform/security/security.go: ResetSMSDailyBudgetCounters",                // ARC-018
	"internal/platform/signedurl/signedurl.go: computeSignature",                         // ARC-018
	"internal/platform/signedurl/signedurl.go: resetDefaultSignerForTest",                // ARC-018
	"internal/platform/valid/date.go: Date.MarshalJSON",                                  // ARC-018
	"internal/platform/valid/date.go: Date.UnmarshalJSON",                                // ARC-018
	"internal/webui/webui.go: buildFramedSPA",                                            // ARC-018
	"internal/webui/webui.go: buildSPA",                                                  // ARC-018
	"internal/webui/webui.go: consoleConfigJS",                                           // ARC-018
	"internal/webui/webui.go: formPostBridge",                                            // ARC-018
	"internal/webui/webui.go: identityConfigJS",                                          // ARC-018
	"internal/webui/webui.go: identityFrameAncestors",                                    // ARC-018
	"internal/webui/webui.go: identityMounts",                                            // ARC-018
	"internal/webui/webui.go: serveIndex",                                                // ARC-018
	"internal/webui/webui.go: setStaticSecurityHeaders",                                  // ARC-018
	"internal/webui/webui.go: spaFiles",                                                  // ARC-018
	"internal/webui/webui.go: withForwardedPrefix",                                       // ARC-018
}
