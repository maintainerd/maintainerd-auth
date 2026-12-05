package arch

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// R17 / ARC-002: the management audit trail belongs to the service that makes
// the change (inside its unit of work), not to a transport. Today 21 REST
// handlers still write it through auditlog.Record; no new handler may, and the
// list may only shrink as each domain moves its audit into the service.
func TestHandlersDoNotWriteAudit(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		base := filepath.Base(f.path)
		if f.pkg == "internal/auditlog" || !strings.HasPrefix(base, "handler_") {
			continue
		}
		if slices.Contains(imports(f.ast), "internal/auditlog") {
			got[f.path] = true
		}
	}
	ratchet(t, "R17 handler writes audit", got, []string{
		"internal/client/handler_client.go",
		"internal/federation/handler_workload_identity_federation.go",
		"internal/iam/handler_api.go",
		"internal/iam/handler_permission.go",
		"internal/iam/handler_policy.go",
		"internal/iam/handler_role.go",
		"internal/iam/handler_service.go",
		"internal/idp/handler_federation.go",
		"internal/idp/handler_provider.go",
		"internal/idp/handler_registration_flow.go",
		"internal/invite/handler_invite.go",
		"internal/mfa/handler_mfa.go",
		"internal/tenant/handler_setting.go",
		"internal/tenant/handler_tenant.go",
		"internal/user/handler_account.go",
		"internal/user/handler_data_erasure.go",
		"internal/user/handler_profile.go",
		"internal/user/handler_setting.go",
		"internal/user/handler_user.go",
		"internal/user/handler_user_consent.go",
		"internal/user/handler_user_trusted_device.go",
	})
}
