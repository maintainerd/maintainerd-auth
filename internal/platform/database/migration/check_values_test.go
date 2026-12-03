package migration

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// checkAllows reports whether the named CHECK constraint, as written in this
// package's migration source, lists value. Only the text after the constraint
// name up to its closing parenthesis group is searched.
func checkAllows(t *testing.T, constraint, value string) bool {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)CONSTRAINT ` + regexp.QuoteMeta(constraint) + `\s+CHECK\s*\((.*?)\)\s*\)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := re.FindSubmatch(src); m != nil {
			return strings.Contains(string(m[1]), "'"+value+"'")
		}
	}
	t.Fatalf("constraint %s not found in any migration", constraint)
	return false
}

// TestCheckConstraintsAcceptWrittenValues pins every enum value the code writes
// to a CHECK-constrained column (DAT-002). sqlmock never evaluates a CHECK, so
// a value missing from the list only fails against real Postgres (SQLSTATE 23514).
func TestCheckConstraintsAcceptWrittenValues(t *testing.T) {
	cases := []struct{ constraint, value, writer string }{
		{"chk_oauth_device_codes_status", "consumed", "oauth.DeviceCodeStatusConsumed (repository_device_code.go MarkConsumed)"},
		{"chk_user_sessions_revoked_reason", "user_deleted", "user/service_user.go Delete"},
		{"chk_account_link_requests_status", "used", "authn/repository_account_link_request.go ConsumeConfirmed"},
		{"chk_user_identities_provisioning_source", "admin_link", "user/service_user.go LinkIdentity"},
	}
	for _, reason := range []string{
		shared.SessionRevokeLogout, shared.SessionRevokeAdmin, shared.SessionRevokePasswordChange,
		shared.SessionRevokePasswordReset, shared.SessionRevokeMFAChange, shared.SessionRevokeExpired,
		shared.SessionRevokeConcurrent, shared.SessionRevokeSuspicious, shared.SessionRevokeUserRevoke,
		shared.SessionRevokeRoleChange,
	} {
		cases = append(cases, struct{ constraint, value, writer string }{"chk_user_sessions_revoked_reason", reason, "shared.SessionRevoke*"})
	}
	// DAT-016: tenant and role statuses the validators accept.
	for _, s := range []string{shared.StatusActive, shared.StatusInactive, shared.StatusPending, shared.StatusSuspended} {
		cases = append(cases, struct{ constraint, value, writer string }{"chk_tenants_status", s, "tenant/validation_tenant.go, setup"})
	}
	for _, s := range []string{shared.StatusActive, shared.StatusInactive} {
		cases = append(cases, struct{ constraint, value, writer string }{"chk_roles_status", s, "iam/validation_role.go"})
	}
	// DAT-016: OTP channels written by mfa, authn (SMS login) and user, and the
	// one event-route channel.
	for _, ch := range []string{"sms", "email", "sms_login", "email_change", "phone_verify"} {
		cases = append(cases, struct{ constraint, value, writer string }{"chk_user_otps_channel", ch, "mfa, authn/service_sms_login.go, user/service_account.go"})
	}
	cases = append(cases, struct{ constraint, value, writer string }{"chk_event_routes_channel", "rabbitmq", "event/service_management.go"})
	for _, c := range cases {
		if !checkAllows(t, c.constraint, c.value) {
			t.Errorf("%s rejects %q, which %s writes", c.constraint, c.value, c.writer)
		}
	}
}
