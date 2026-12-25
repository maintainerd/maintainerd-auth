package arch

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// R4 / R14 / ARC-004: a domain reaches another domain's table through the
// owner's port, never with raw SQL. Every `.Table("x")` literal outside
// migrations and seeders is listed as "x in <package>"; a new pair fails, so
// no package starts issuing raw SQL against a table it did not touch before.
func TestRawTableAccessOnlyShrinks(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if strings.Contains(f.pkg, "/migration") || strings.Contains(f.pkg, "/seeder") {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Table" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			table, _ := strconv.Unquote(lit.Value)
			if strings.HasPrefix(table, "(?)") {
				return true // a subquery built from another query names no table
			}
			// "users u" and "users AS u" name the same table.
			table = strings.Fields(table)[0]
			got[table+" in "+f.pkg] = true
			return true
		})
	}
	ratchet(t, "R4 raw table access", got, rawTableAllowList)
}
