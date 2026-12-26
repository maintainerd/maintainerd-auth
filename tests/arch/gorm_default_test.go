package arch

import (
	"go/ast"
	"regexp"
	"testing"
)

// nonZeroDefault matches a GORM default other than 0 or false.
var nonZeroDefault = regexp.MustCompile(`gorm:"[^"]*\bdefault:'?([1-9]|true)`)

// TestModelsStoreTheirZeroValues: GORM leaves a zero value out of the INSERT
// when the field has a `default:` tag, and the database default wins. On an int
// or bool that turns an explicit 0 or false into something else without an
// error: webhooks lost a retry and "no SMS limit" was stored as 1000 (PLT-059).
// Drop the tag and set the default in Go, or use a pointer.
func TestModelsStoreTheirZeroValues(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				typ, ok := field.Type.(*ast.Ident)
				if !ok || field.Tag == nil || len(field.Names) == 0 {
					continue
				}
				switch typ.Name {
				case "bool", "int", "int16", "int32", "int64", "float64":
					if nonZeroDefault.MatchString(field.Tag.Value) {
						got[f.path+": "+spec.Name.Name+"."+field.Names[0].Name] = true
					}
				}
			}
			return true
		})
	}
	ratchet(t, "PLT-059 an int or bool column with a non-zero GORM default", got, []string{
		// No caller creates these with 0 or false: the value is a constant, is
		// raised to at least 1 before the insert, or cannot be set on create.
		"internal/authn/model_user_session.go: UserSession.IdleTimeoutSeconds",
		"internal/event/model_event_route.go: EventRoute.Enabled",
		"internal/event/model_event_type.go: EventType.IsActive",
		"internal/event/model_event_type.go: EventType.Version",
		"internal/event/model_outbox.go: Outbox.EventVersion",
		"internal/iam/model_api.go: API.IncludePermissionsInToken",
		"internal/mfa/model_mfa_totp_secret.go: UserMFATOTPSecret.Digits",
		"internal/mfa/model_mfa_totp_secret.go: UserMFATOTPSecret.Period",
		"internal/oauth/deps.go: Client.AllowRegistration",
		"internal/oauth/model_ciba_request.go: OAuthCIBARequest.Interval",
		"internal/oauth/model_device_code.go: OAuthDeviceCode.Interval",
		"internal/secpolicy/model_setting.go: SecuritySetting.Version",
	})
}
