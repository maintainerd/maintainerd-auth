package arch

import (
	"go/ast"
	"strconv"
	"testing"
)

// R20 / ARC-020: only platform/config reads the environment; everything else
// receives values through config or a constructor. The remaining readers are
// listed as "<package>: <VARIABLE>" and may only shrink.
func TestEnvironmentReadOnlyByConfig(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg == "internal/platform/config" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "os" || (sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv") {
				return true
			}
			name := "?"
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				name, _ = strconv.Unquote(lit.Value)
			}
			got[f.pkg+": "+name] = true
			return true
		})
	}
	ratchet(t, "R20 environment read outside config", got, []string{
		"internal/platform/middleware: TRUSTED_PROXY_CIDRS",
		"internal/platform/middleware: TRUSTED_PROXY_HOPS",
		"internal/platform/middleware: TRUST_ALL_PROXIES",
		"internal/platform/security: CAPTCHA_MIN_SCORE",
		"internal/platform/security: CAPTCHA_SECRET",
		"internal/platform/security: CAPTCHA_VERIFY_URL",
		"internal/platform/security: MAINTAINERD_DEV_LOG_OTP",
	})
}

// ARC-020: the shared request-context failure messages are spelled once, in
// platform/response, so 200+ handlers cannot drift apart.
func TestSharedResponseMessagesAreConstants(t *testing.T) {
	shared := map[string]bool{`"Tenant not found in context"`: true, `"User not found in context"`: true}
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg == "internal/platform/response" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && shared[lit.Value] {
				got[f.path+": "+lit.Value] = true
			}
			return true
		})
	}
	ratchet(t, "ARC-020 shared response messages", got, nil)
}
