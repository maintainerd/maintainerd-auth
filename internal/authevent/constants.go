package authevent

// AuthEvent category constants aligned with the OWASP Logging Vocabulary.
//
// Only event types that some code path emits are declared below; add a type
// together with its emit site.
const (
	AuthEventCategoryAuthn   = "AUTHN"
	AuthEventCategoryAuthz   = "AUTHZ"
	AuthEventCategorySession = "SESSION"
	AuthEventCategoryUser    = "USER"
	AuthEventCategorySystem  = "SYSTEM"
)

// AuthEvent severity constants mapped from OWASP Logging Vocabulary levels.
const (
	AuthEventSeverityInfo     = "INFO"
	AuthEventSeverityWarn     = "WARN"
	AuthEventSeverityCritical = "CRITICAL"
)

// AuthEvent result constants required by PCI DSS 10.2.
const (
	AuthEventResultSuccess = "success"
	AuthEventResultFailure = "failure"
)

// OWASP Logging Vocabulary event type constants for the AUTHN category.
const (
	AuthEventTypeMFAEnrolled           = "authn_mfa_enrolled"
	AuthEventTypeMFAReset              = "authn_mfa_reset"
	AuthEventTypeMFARemoved            = "authn_mfa_removed"
	AuthEventTypeMFABackupCodesRenewed = "authn_mfa_backup_codes_renewed"
	AuthEventTypeMFATrustedDeviceTrust = "authn_mfa_trusted_device_trust"
	AuthEventTypeMFATrustedDeviceSkip  = "authn_mfa_trusted_device_skip"
	AuthEventTypeLoginSuccess          = "authn_login_success"
	AuthEventTypeLoginFail             = "authn_login_fail"
	AuthEventTypeLoginLock             = "authn_login_lock"
	AuthEventTypePasswordChange        = "authn_password_change"
	AuthEventTypePasswordChangeFail    = "authn_password_change_fail"
	AuthEventTypeTokenCreated          = "authn_token_created" // #nosec G101 -- a protocol identifier or name, not a credential
	AuthEventTypeTokenReuse            = "authn_token_reuse"   // #nosec G101 -- a protocol identifier or name, not a credential
	AuthEventTypeImpossibleTravel      = "authn_impossible_travel"
	AuthEventTypeNewDevice             = "authn_new_device"
	AuthEventTypeOAuthAuthorize        = "authn_oauth_authorize"
	AuthEventTypeOAuthConsent          = "authn_oauth_consent"
	AuthEventTypeOAuthConsentDeny      = "authn_oauth_consent_deny"
	AuthEventTypeOAuthConsentRevoke    = "authn_oauth_consent_revoke"
	AuthEventTypeOAuthTokenExchange    = "authn_oauth_token_exchange" // #nosec G101 -- a protocol identifier or name, not a credential
	AuthEventTypeOAuthTokenRefresh     = "authn_oauth_token_refresh"  // #nosec G101 -- a protocol identifier or name, not a credential
	AuthEventTypeOAuthTokenRevoke      = "authn_oauth_token_revoke"   // #nosec G101 -- a protocol identifier or name, not a credential
	AuthEventTypeOAuthClientAuth       = "authn_oauth_client_auth"
	AuthEventTypeOAuthClientAuthFail   = "authn_oauth_client_auth_fail"
)

// OWASP Logging Vocabulary event type constants for the AUTHZ category.
const (
	AuthEventTypeAuthzFail   = "authz_fail"
	AuthEventTypeAuthzChange = "authz_change"
	AuthEventTypeAuthzAdmin  = "authz_admin"

	// SYSTEM category: access to the audit trail itself (PCI 10.2.3).
	AuthEventTypeAuditExport = "system_audit_export"

	AuthEventTypeIAMPolicyUpdated         = "iam.policy.updated"
	AuthEventTypeIAMServicePolicyAssigned = "iam.service.policy.assigned"
	AuthEventTypeIAMServicePolicyRemoved  = "iam.service.policy.removed"
)

// OWASP Logging Vocabulary event type constants for the SESSION category.
const (
	AuthEventTypeSessionExpired = "session_expired"
)

// OWASP Logging Vocabulary event type constants for the USER category.
const (
	AuthEventTypeUserCreated = "user_created"
	AuthEventTypeUserUpdated = "user_updated"
	AuthEventTypeUserDeleted = "user_deleted"
	// Self-service account deletion (D1, D9): requested, cancelled, erased.
	AuthEventTypeUserDeletionRequested = "user_deletion_requested"
	AuthEventTypeUserDeletionCancelled = "user_deletion_cancelled"
	AuthEventTypeUserErased            = "user_erased"
)

// OWASP Logging Vocabulary event type constants for the PRIVILEGE category.
const (
	AuthEventTypePrivilegePermissionsChanged = "privilege_permissions_changed"
)

// OWASP Logging Vocabulary event type constants for the SYSTEM category.
const (
	AuthEventTypeMaintenanceConfigUpdated = "sys_maintenance_config_updated"
)
