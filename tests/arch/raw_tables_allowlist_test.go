package arch

// rawTableAllowList is today's raw `.Table("x")` use, owners included. It may
// only shrink (ARC-004).
var rawTableAllowList = []string{
	"branding in internal/branding",
	"clients in internal/app",
	"email_config in internal/platform/email",
	"email_templates in internal/platform/email",
	"permissions in internal/iam",
	"policies in internal/iam",
	"policies in internal/tenant",
	"role_permissions in internal/client",
	"roles in internal/iam",
	"service_policies in internal/client",
	"services in internal/federation",
	"sms_config in internal/platform/sms",
	"sms_templates in internal/platform/sms",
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
	"user_roles in internal/client",
	"user_roles in internal/user",
	"webhook_endpoint_events in internal/webhook",
}
