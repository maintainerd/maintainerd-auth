package arch

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// A row in another tenant must answer exactly like a missing row. Wording such
// as "X not found or access denied" on one path and "X not found" on the other
// tells a caller the id exists elsewhere, so the phrase may not come back; and
// apperror.NewNotFound appends " not found" itself, so its argument is the
// entity alone ("role", not "role not found", which renders twice).
func TestNotFoundMessagesAreNoExistenceOracle(t *testing.T) {
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if n.Kind == token.STRING && strings.Contains(strings.ToLower(n.Value), "or access denied") {
					t.Errorf("%s: %s: a cross-tenant miss must read like a plain miss", f.path, n.Value)
				}
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "NewNotFound" || len(n.Args) != 1 {
					return true
				}
				if lit, ok := n.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if v, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(v, "not found") {
						t.Errorf("%s: NewNotFound(%s) renders %q; pass the entity alone", f.path, lit.Value, v+" not found")
					}
				}
			}
			return true
		})
	}
}
