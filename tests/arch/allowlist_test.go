package arch

// Today's violations. Entries may only be deleted, never added.

// R2: platform packages importing a non-platform internal package (ARC-010, ARC-011).
var platformImportAllowList = []string{
	"internal/platform/cache -> internal/authctx",
	"internal/platform/cookie -> internal/shared",
	"internal/platform/email -> internal/shared",
	"internal/platform/middleware -> internal/authctx",
	"internal/platform/middleware -> internal/shared",
	"internal/platform/runner -> internal/setup/seeder",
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
	"internal/oauth -> internal/authn",
	"internal/oauth -> internal/branding",
	"internal/oauth -> internal/client",
	"internal/oauth -> internal/invite",
	"internal/oauth -> internal/mfa",
	"internal/oauth -> internal/notifier",
	"internal/oauth -> internal/user",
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
	"branding in internal/setup/seeder",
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

// DAT-012: files that open a transaction without a request context. Their
// methods take no ctx yet (repository signatures, DAT-012 items 1-2).
var txWithoutContextAllowList = []string{
	"internal/authevent/repository_event.go",
	"internal/platform/database/base_repository.go",
}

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
	"internal/iam/handler_authorization_grpc.go",
}
