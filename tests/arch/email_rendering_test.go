package arch

import (
	"strings"
	"testing"
)

// ARC-005 / PLT-024: email bodies are rendered by platform/email alone. Four
// services rendered their own, so a fix to the shared renderer missed them.
func TestHTMLTemplateStaysInTheEmailRenderer(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, imp := range f.ast.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "html/template" && f.pkg != "internal/platform/email" {
				got[f.pkg] = true
			}
		}
	}
	ratchet(t, "html/template outside platform/email", got, []string{
		"internal/branding", // parses a template to refuse a broken one on save
		"internal/oauth",    // the logout page, not an email
	})
}
