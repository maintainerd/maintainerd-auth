package arch

// rawTableAllowList is today's raw `.Table("x")` use, owners included. It may
// only shrink (ARC-004).
var rawTableAllowList = []string{
	"branding in internal/branding",
	"clients in internal/app",
	"permissions in internal/iam",
	"policies in internal/iam",
	"policies in internal/tenant",
	"roles in internal/iam",
	"services in internal/federation",
	"tenant_event_types in internal/event",
	"tenant_members in internal/user",
	"tenants in internal/app",
	"tenant_slug_history in internal/tenant",
	"user_consents in internal/user",
	"user_identities in internal/user",
	"user_mfa_backup_codes in internal/user",
	"user_mfa_emails in internal/user",
	"user_mfa_phones in internal/user",
	"user_mfa_webauthn_credentials in internal/user",
	"user_roles in internal/user",
	"webhook_endpoint_events in internal/webhook",
}
