package arch

import (
	"go/ast"
	"go/token"
	"strings"
	"testing"
)

// PLT-054: "err != nil || x == nil" may not answer not found, unauthorized or
// forbidden directly: a failed lookup would read as "it does not exist" or
// "sign in again". Pass the error through apperror.OnMiss.
func TestFailedLookupIsNotAMiss(t *testing.T) {
	missing := map[string]bool{"NewNotFound": true, "NewNotFoundWithReason": true, "NewUnauthorized": true, "NewForbidden": true, "NewUnauthorizedWithCode": true, "NewForbiddenWithCode": true}
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				branch, ok := n.(*ast.IfStmt)
				if !ok || !failsOrMisses(branch.Cond) {
					return true
				}
				for _, stmt := range branch.Body.List {
					ret, ok := stmt.(*ast.ReturnStmt)
					if !ok {
						continue
					}
					for _, result := range ret.Results {
						if call, ok := result.(*ast.CallExpr); ok {
							if sel, ok := call.Fun.(*ast.SelectorExpr); ok && missing[sel.Sel.Name] {
								got[f.path+": "+fn.Name.Name] = true
							}
						}
					}
				}
				return true
			})
		}
	}
	ratchet(t, "PLT-054 a failed lookup is not a miss", got, []string{
		// Neither reads a store: a bad relay state is the caller's.
		"internal/idp/service_saml.go: HandleSAMLResponse",
		// VerifyTOTP's own errors say the code or the factor is unusable.
		"internal/mfa/service_mfa.go: verifyFactor",
	})
}

// failsOrMisses reports whether cond starts with "<err> != nil ||".
func failsOrMisses(cond ast.Expr) bool {
	or, ok := cond.(*ast.BinaryExpr)
	if !ok || or.Op != token.LOR {
		return false
	}
	if inner, ok := or.X.(*ast.BinaryExpr); ok && inner.Op == token.LOR {
		return failsOrMisses(inner)
	}
	left, ok := or.X.(*ast.BinaryExpr)
	if !ok || left.Op != token.NEQ {
		return false
	}
	id, ok := left.X.(*ast.Ident)
	return ok && strings.HasSuffix(strings.ToLower(id.Name), "err")
}
