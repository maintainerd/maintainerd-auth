package arch

import (
	"go/ast"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// R17 / ARC-002: the management audit trail belongs to the service that makes
// the change (inside its unit of work), not to a transport. No handler may
// import auditlog to write it.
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
	ratchet(t, "R17 handler writes audit", got, nil)
}

// R17 / ARC-002 row 17: security.LogSecurityEvent is operational logging only
// (slog, never persisted). The durable records are the management audit log
// and authevent, so a new security fact goes to one of those; the calls that
// remain may only shrink.
const maxLogSecurityEventCalls = 71

func TestLogSecurityEventCallsOnlyShrink(t *testing.T) {
	got := 0
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fn := call.Fun.(type) {
			case *ast.SelectorExpr:
				if fn.Sel.Name == "LogSecurityEvent" {
					got++
				}
			case *ast.Ident:
				if fn.Name == "LogSecurityEvent" {
					got++
				}
			}
			return true
		})
	}
	countRatchet(t, "R17 LogSecurityEvent calls", got, maxLogSecurityEventCalls)
}
