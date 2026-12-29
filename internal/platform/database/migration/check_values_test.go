package migration

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/event"
	"github.com/maintainerd/maintainerd-auth/internal/oauth"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// migrationSource returns the concatenated non-test migration sources.
func migrationSource(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(src)
	}
	return b.String()
}

// checkAllows reports whether the named CHECK constraint, as written in this
// package's migration source, lists value. Only the text after the constraint
// name up to its closing parenthesis group is searched.
func checkAllows(t *testing.T, src, constraint, value string) bool {
	t.Helper()
	re := regexp.MustCompile(`(?s)CONSTRAINT ` + regexp.QuoteMeta(constraint) + `\s+CHECK\s*\((.*?)\)\s*\)`)
	m := re.FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("constraint %s not found in any migration", constraint)
	}
	return strings.Contains(m[1], "'"+value+"'")
}

// enumChecks pins, for every enum CHECK (`col IN (...)`), the values the code
// writes to that column (DAT-002 item 7, DAT-016). Go constants are used where
// the writer has them; literal lists name the writer that owns them.
func enumChecks() map[string][]string {
	sessionReasons := []string{
		shared.SessionRevokeLogout, shared.SessionRevokeAdmin, shared.SessionRevokePasswordChange,
		shared.SessionRevokePasswordReset, shared.SessionRevokeMFAChange, shared.SessionRevokeExpired,
		shared.SessionRevokeConcurrent, shared.SessionRevokeSuspicious, shared.SessionRevokeUserRevoke,
		shared.SessionRevokeRoleChange, "user_deleted", // user/service_user.go Delete
	}
	activeInactive := []string{shared.StatusActive, shared.StatusInactive}
	idpProviders := []string{
		shared.IDPProviderMaintainerd, shared.IDPProviderCognito, shared.IDPProviderAuth0, shared.IDPProviderGoogle,
		shared.IDPProviderFacebook, shared.IDPProviderGitHub, shared.IDPProviderGitLab, shared.IDPProviderMicrosoft,
		shared.IDPProviderLinkedIn, shared.IDPProviderTwitter, shared.IDPProviderSAML,
	}
	tokenTypes := []string{ // oauth/validation_token_exchange.go, federation/service_workload_exchange.go
		"urn:ietf:params:oauth:token-type:access_token", "urn:ietf:params:oauth:token-type:refresh_token",
		"urn:ietf:params:oauth:token-type:id_token", "urn:ietf:params:oauth:token-type:jwt",
	}
	return map[string][]string{
		"chk_tenants_status":                   {shared.StatusActive, shared.StatusInactive, shared.StatusPending, shared.StatusSuspended},
		"chk_roles_status":                     activeInactive,
		"chk_email_config_status":              activeInactive,
		"chk_email_config_encryption":          {"tls", "ssl", "none"}, // notifier/validation_email_config.go
		"chk_email_config_provider":            {"smtp"},               // notifier email config
		"chk_sms_config_status":                activeInactive,
		"chk_sms_config_provider":              {"twilio", "sns", "vonage", "log"}, // platform/sms factory
		"chk_services_status":                  {shared.StatusActive, shared.StatusMaintenance, shared.StatusDeprecated, shared.StatusInactive},
		"chk_identity_providers_provider_type": {shared.IDPTypeSystem, shared.IDPTypeSocial, shared.IDPTypeEnterprise, shared.IDPTypeSAML},
		"chk_identity_providers_status":        activeInactive,
		"chk_identity_providers_provider":      idpProviders,
		"chk_clients_token_auth_method": {"client_secret_basic", "client_secret_post", "none", "private_key_jwt",
			"client_secret_jwt", "tls_client_auth", "self_signed_tls_client_auth"}, // client/validation_client.go
		"chk_clients_client_type":  {shared.ClientTypeTraditional, shared.ClientTypeSPA, shared.ClientTypeMobile, shared.ClientTypeM2M},
		"chk_clients_required_acr": {"1", "2"},         // client/config_mapping.go validRequiredACRs
		"chk_clients_id_token_alg": {"RS256", "PS256"}, // client/config_mapping.go ValidIDTokenSigningAlgs
		"chk_clients_status":       activeInactive,
		"chk_client_uris_type": {shared.ClientURITypeRedirect, shared.ClientURITypeOrigin, shared.ClientURITypeLogout,
			shared.ClientURITypeLogin, shared.ClientURITypeCORSOrigin},
		"chk_users_status":                        {shared.StatusActive, shared.StatusInactive, shared.StatusPending, shared.StatusSuspended},
		"chk_user_identities_provisioning_source": {"jit", "scim", "manual", "invite", "import", "admin_link"},
		"chk_user_identities_provider":            idpProviders,
		"chk_user_tokens_token_type": {shared.TokenTypeSession, shared.TokenTypeEmailVerification, shared.TokenTypePasswordReset,
			shared.TokenTypeMagicLink, shared.TokenTypeMFATrustedDevice, shared.TokenTypeAccountDeletionCancel},
		"chk_user_otps_channel":             {"sms", "email", "sms_login", "email_change", "phone_verify"}, // mfa, authn, user
		"chk_profiles_gender":               {shared.GenderMale, shared.GenderFemale, shared.GenderOther, shared.GenderPreferNotToSay},
		"chk_profile_pictures_type":         {"image/png", "image/jpeg", "image/webp", "image/gif"},
		"chk_brand_images_type":             {"image/png", "image/jpeg", "image/webp", "image/gif"},
		"chk_webauthn_challenges_operation": {"registration", "authentication"},
		"chk_user_consents_type":            {"terms_of_service", "privacy_policy", "data_processing"},
		"chk_user_sessions_revoked_reason":  sessionReasons,
		"chk_account_link_requests_status":  {"pending", "confirmed", "rejected", "expired", "used"},
		"chk_data_erasure_requests_status":  {"pending", "in_progress", "completed", "rejected", "on_hold", "cancelled"},
		"chk_tenant_members_role":           {shared.TenantRoleOwner, shared.TenantRoleAdmin, shared.TenantRoleMember},
		"chk_invites_member_role":           {shared.TenantRoleOwner, shared.TenantRoleAdmin, shared.TenantRoleMember},
		"chk_invites_status":                {shared.StatusPending, shared.StatusAccepted, "expired", shared.StatusRevoked},
		"chk_ip_restriction_rules_type":     {shared.IPRuleTypeAllow, shared.IPRuleTypeDeny},
		"chk_ip_restriction_rules_status":   activeInactive,
		"chk_security_settings_audit_change_type": { // secpolicy/service_setting.go "update_" + key + "_config"
			"update_mfa_config", "update_password_config", "update_session_config", "update_threat_config",
			"update_lockout_config", "update_registration_config", "update_token_config"},
		"chk_management_audit_log_outcome": {"success", "failure", "partial"},
		"chk_email_templates_status":       activeInactive,
		"chk_sms_templates_status":         activeInactive,
		"chk_auth_events_category": {authevent.AuthEventCategoryAuthn, authevent.AuthEventCategoryAuthz,
			authevent.AuthEventCategorySession, authevent.AuthEventCategoryUser, authevent.AuthEventCategorySystem},
		"chk_auth_events_severity":                   {authevent.AuthEventSeverityInfo, authevent.AuthEventSeverityWarn, authevent.AuthEventSeverityCritical},
		"chk_auth_events_result":                     {authevent.AuthEventResultSuccess, authevent.AuthEventResultFailure},
		"chk_oauth_auth_code_method":                 {"S256"},
		"chk_oauth_consent_challenge_method":         {"S256"},
		"chk_oauth_consent_challenges_response_type": {oauth.ResponseTypeCode},
		"chk_oauth_par_code_challenge_method":        {"S256"},
		"chk_oauth_par_requests_response_type":       {oauth.ResponseTypeCode},
		"chk_oauth_device_codes_status": {oauth.DeviceCodeStatusPending, oauth.DeviceCodeStatusApproved,
			oauth.DeviceCodeStatusDenied, oauth.DeviceCodeStatusExpired, oauth.DeviceCodeStatusConsumed},
		"chk_oauth_ciba_requests_status":                     {oauth.CIBAStatusPending, oauth.CIBAStatusApproved, oauth.CIBAStatusDenied, oauth.CIBAStatusExpired},
		"chk_oauth_broker_sessions_challenge_method":         {"S256"},
		"chk_oauth_broker_sessions_purpose":                  {oauth.BrokerPurposeLogin, oauth.BrokerPurposeLink},
		"chk_oauth_authorize_requests_status":                {"pending", "consumed", "expired", "error"},
		"chk_oauth_authorize_requests_response_type":         {oauth.ResponseTypeCode},
		"chk_oauth_authorize_requests_screen_hint":           {"signup", "login"}, // oauth/validation_authorize.go
		"chk_oauth_authorize_requests_code_challenge_method": {"S256"},
		"chk_oauth_token_revocations_type":                   {"access_token", "id_token"},
		"chk_oauth_token_revocations_reason":                 {"logout", "password_change", "admin_revoke", "security_event"},
		"chk_oauth_token_exchanges_type":                     {"impersonation", "delegation"},
		"chk_oauth_token_exchanges_subject_token_type":       tokenTypes,
		"chk_oauth_token_exchanges_requested_token_type":     tokenTypes,
		"chk_signing_keys_algorithm":                         {"RS256", "RS384", "RS512", "ES256", "ES384", "ES512", "EdDSA"},
		"chk_signing_keys_use":                               {"sig", "enc"},
		"chk_signing_keys_status":                            {"active", "retired", "compromised"},
		"chk_event_types_category": {event.CategoryUser, event.CategoryTenant, event.CategoryIAM, event.CategoryClient,
			event.CategorySession, event.CategoryService, event.CategoryAPI},
		"chk_webhook_endpoints_status":              {"active", "inactive", "quarantined"},
		"chk_webhook_delivery_history_final_status": {"pending", "success", "failed", "dead_letter"},
		"chk_event_routes_channel":                  {"rabbitmq"}, // event/service_event_route.go
	}
}

// TestCheckConstraintsAcceptWrittenValues pins every enum value the code writes
// to a CHECK-constrained column (DAT-002). sqlmock never evaluates a CHECK, so
// a value missing from the list only fails against real Postgres (SQLSTATE 23514).
func TestCheckConstraintsAcceptWrittenValues(t *testing.T) {
	src := migrationSource(t)
	for constraint, values := range enumChecks() {
		for _, v := range values {
			if !checkAllows(t, src, constraint, v) {
				t.Errorf("%s rejects %q, which the code writes", constraint, v)
			}
		}
	}
}

// TestEveryEnumCheckIsPinned fails when a migration adds a `col IN (...)` CHECK
// that enumChecks does not cover, so a new vocabulary cannot drift from its
// writers unnoticed (DAT-002 item 7).
func TestEveryEnumCheckIsPinned(t *testing.T) {
	re := regexp.MustCompile(`CONSTRAINT (chk_\w+)\s+CHECK\s*\(\s*(?:\w+\s+IS NULL OR\s+)?\w+\s+IN\s*\(`)
	pinned := enumChecks()
	found := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(migrationSource(t), -1) {
		found[m[1]] = true
		if _, ok := pinned[m[1]]; !ok {
			t.Errorf("enum CHECK %s has no entry in enumChecks; list the values its writers use", m[1])
		}
	}
	for c := range pinned {
		if !found[c] {
			t.Errorf("enumChecks pins %s, which no migration declares as an enum CHECK", c)
		}
	}
}
