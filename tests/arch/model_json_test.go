package arch

import (
	"go/ast"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// D11 (DAT-020 item 6): database models are never serialised. Responses, audit
// snapshots, cache entries and event payloads go through DTOs, so a GORM model
// (model_*.go) carries no `json` tag, and secrets stay out by construction
// rather than through json:"-". Files still tagged are listed; the list may
// only shrink.
func TestModelsCarryNoJSONTags(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if !strings.HasPrefix(filepath.Base(f.path), "model_") {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			field, ok := n.(*ast.Field)
			if !ok || field.Tag == nil {
				return true
			}
			if _, has := reflect.StructTag(strings.Trim(field.Tag.Value, "`")).Lookup("json"); has {
				got[f.path] = true
			}
			return true
		})
	}
	ratchet(t, "D11 model has json tags", got, []string{
		"internal/branding/model_branding.go",
		"internal/event/model_event_route.go",
		"internal/event/model_event_type.go",
		"internal/event/model_outbox.go",
		"internal/event/model_tenant_event_type.go",
		"internal/federation/model_workload_identity_federation.go",
		"internal/invite/model_invite.go",
		"internal/notifier/model_email_config.go",
		"internal/notifier/model_sms_config.go",
		"internal/secpolicy/model_ip_restriction_rule.go",
		"internal/secpolicy/model_setting.go",
		"internal/secpolicy/model_settings_audit.go",
		"internal/user/model_user.go",
		"internal/webhook/model_delivery_history.go",
		"internal/webhook/model_endpoint.go",
		"internal/webhook/model_endpoint_event.go",
	})
}
