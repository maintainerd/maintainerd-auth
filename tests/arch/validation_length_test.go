package arch

import (
	"go/ast"
	"testing"
)

// IAM-040: ozzo's validation.Length counts bytes for a string, so a limit shown
// to the user in characters refused 200 "é". validation.RuneLength counts
// characters for a string and behaves the same as Length for slices, maps and
// byte slices, so no source file may call validation.Length.
func TestValidationLengthIsRuneLength(t *testing.T) {
	var bad []string
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Length" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "validation" {
				bad = append(bad, f.path)
			}
			return true
		})
	}
	if len(bad) > 0 {
		t.Errorf("validation.Length counts bytes; use validation.RuneLength in: %v", bad)
	}
}
