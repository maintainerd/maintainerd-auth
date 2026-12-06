package shared

// Status constants shared across models.
// Use these instead of bare string literals to prevent typos and enable
// IDE-assisted refactoring.
const (
	// General entity statuses
	StatusActive    = "active"
	StatusInactive  = "inactive"
	StatusPending   = "pending"
	StatusSuspended = "suspended"

	// Service-specific statuses
	StatusMaintenance = "maintenance"
	StatusDeprecated  = "deprecated"

	// Invite-specific statuses (Invite.Status)
	StatusAccepted = "accepted"
	StatusRevoked  = "revoked"

	// Token types (UserToken.TokenType)
	TokenTypeEmailVerification = "user:email:verification" // #nosec G101 -- a protocol identifier or name, not a credential
	TokenTypePasswordReset     = "user:password:reset"
	TokenTypeMagicLink         = "user:magic_link"
	TokenTypeSession           = "user:session"
	TokenTypeMFATrustedDevice  = "user:mfa:trusted_device"
	// TokenTypeAccountDeletionCancel is the emailed link that cancels a
	// pending self-service account deletion (D1).
	TokenTypeAccountDeletionCancel = "user:account:deletion_cancel"

	// Default OAuth token response values.
	DefaultAccessTokenExpiresIn = 3600
	DefaultTokenScope           = "openid profile email"

	// Role names (Role.Name) — system-defined roles
	RoleSuperAdmin = "super-admin"
	RoleRegistered = "registered"

	// Tenant member roles (TenantMember.Role)
	TenantRoleOwner  = "owner"
	TenantRoleAdmin  = "admin"
	TenantRoleMember = "member"

	// Client types (Client.ClientType)
	ClientTypeTraditional = "traditional"
	ClientTypeSPA         = "spa"
	ClientTypeMobile      = "mobile"
	ClientTypeM2M         = "m2m"

	// Seeded first-party clients (Client.Name).
	SystemClientNameAuthConsole  = "auth-console"
	SystemClientNameAuthIdentity = "auth-identity"

	// Client URI types (ClientURI.Type)
	ClientURITypeRedirect   = "redirect_uri"
	ClientURITypeOrigin     = "origin_uri"
	ClientURITypeLogout     = "logout_uri"
	ClientURITypeLogin      = "login_uri"
	ClientURITypeCORSOrigin = "cors_origin_uri"

	// Gender values (Profile.Gender)
	GenderMale           = "male"
	GenderFemale         = "female"
	GenderOther          = "other"
	GenderPreferNotToSay = "prefer_not_to_say"

	// Identity provider names (UserIdentity.Provider)
	ProviderMaintainerd = "maintainerd"

	// Identity provider Provider values (IdentityProvider.Provider)
	IDPProviderMaintainerd = "maintainerd"
	IDPProviderCognito     = "cognito"
	IDPProviderAuth0       = "auth0"
	IDPProviderGoogle      = "google"
	IDPProviderFacebook    = "facebook"
	IDPProviderGitHub      = "github"
	IDPProviderMicrosoft   = "microsoft"
	IDPProviderLinkedIn    = "linkedin"
	IDPProviderTwitter     = "twitter"
	IDPProviderGitLab      = "gitlab"
	IDPProviderSAML        = "saml"

	// Identity provider types (IdentityProvider.ProviderType)
	IDPTypeSystem     = "system"
	IDPTypeSocial     = "social"
	IDPTypeEnterprise = "enterprise"
	IDPTypeSAML       = "saml"
	// IDPTypeIdentity is retained as a compatibility alias while callers move
	// from identity/social to system/social/enterprise.
	IDPTypeIdentity = IDPTypeEnterprise

	// IP restriction rule types (IPRestrictionRule.Type)
	IPRuleTypeAllow = "allow"
	IPRuleTypeDeny  = "deny"

	// Login template styles (LoginTemplate.Template)
	LoginTemplateModern    = "modern"
	LoginTemplateClassic   = "classic"
	LoginTemplateMinimal   = "minimal"
	LoginTemplateCorporate = "corporate"
	LoginTemplateCreative  = "creative"
	LoginTemplateCustom    = "custom"

	// Branding layouts (Branding.Layout)
	BrandingLayoutCentered = "centered"
	BrandingLayoutFullPage = "full_page"
	BrandingLayoutSplit    = "split"

	// Policy statement effects (PolicyStatement.Effect)
	PolicyEffectAllow = "allow"
	PolicyEffectDeny  = "deny"

	// Transport/cache defaults.
	DefaultGRPCAddr             = ":50051"
	DefaultDiscoveryCacheMaxAge = "public, max-age=3600"
)

// Session revocation reasons.
//
// These are a CLOSED vocabulary: user_sessions.revoked_reason carries a CHECK
// constraint (047_create_user_sessions_table.go) listing exactly these values, so a free-text reason
// makes the UPDATE fail with SQLSTATE 23514 the moment it matches a live row —
// which is how "sign out everywhere", admin revoke, password change and password
// reset were all silently broken. Add a constant here AND to that CHECK together.
const (
	SessionRevokeLogout         = "logout"
	SessionRevokeAdmin          = "admin_revoke"
	SessionRevokePasswordChange = "password_change"
	SessionRevokePasswordReset  = "password_reset"
	SessionRevokeMFAChange      = "mfa_change"
	SessionRevokeExpired        = "session_expired"
	SessionRevokeConcurrent     = "concurrent_limit"
	SessionRevokeSuspicious     = "suspicious_activity"
	SessionRevokeUserRevoke     = "user_revoke"
	SessionRevokeRoleChange     = "role_change"
	SessionRevokeUserDeleted    = "user_deleted"
	// SessionRevokeIdentifierChange: the sign-in email, phone or username moved (IDP-022).
	SessionRevokeIdentifierChange = "identifier_change"
)

// ClearUnverifiedPhoneSQL is the `phone` update applied whenever an account's
// email becomes verified: an unverified phone is dropped. It may have been
// typed by whoever registered the email before its owner proved it, and SMS
// login would otherwise let that registrant in (AUN-016, Cognito's rule).
const ClearUnverifiedPhoneSQL = "CASE WHEN is_phone_verified THEN phone END"
