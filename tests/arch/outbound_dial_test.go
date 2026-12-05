package arch

import (
	"go/ast"
	"testing"
)

// outboundDialGuards are the functions every outbound client installs as its
// DialContext. Each resolves once, checks every answer with the shared
// security.IsDisallowedOutbound policy (D4) and dials the validated literal,
// directly or through security.DialOutbound.
var outboundDialGuards = map[string]bool{
	"pinnedSafeDialContext":        true, // webhook
	"clientJWKSResolveAndValidate": true, // client jwks_uri, back-channel logout
	"resolveAndValidate":           true, // upstream IdP
	"federationResolveAndValidate": true, // workload federation
	"DialOutbound":                 true, // shared pinned dial: SMTP
	"smsDialOutbound":              true, // SMS provider calls
}

// Raw dials outside the guards, "path". Entries may only be deleted.
var rawDialAllowList = []string{
	"internal/server/grpctest/harness.go", // in-memory bufconn for tests
}

// TestOutboundDialGuards_ShareOneDenylist (TST-006 case 10): the dial-time
// SSRF guards decide with the one shared policy (no private copy of a denylist
// to drift), every DialContext a client installs is one of them, and a raw
// DialContext call happens only inside a guard.
func TestOutboundDialGuards_ShareOneDenylist(t *testing.T) {
	found := map[string]bool{}
	raw := map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			guard := fn.Recv == nil && outboundDialGuards[fn.Name.Name]
			if guard {
				found[fn.Name.Name] = true
				if !callsSelector(fn.Body, "security", "IsDisallowedOutbound") && !callsSelector(fn.Body, "security", "DialOutbound") &&
					!(f.ast.Name.Name == "security" && callsIdent(fn.Body, "IsDisallowedOutbound")) {
					t.Errorf("%s: dial guard %s does not use security.IsDisallowedOutbound", f.path, fn.Name.Name)
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "DialContext" && !guard {
						raw[f.path] = true
					}
				case *ast.AssignStmt:
					for i, lhs := range x.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "DialContext" && i < len(x.Rhs) {
							requireGuard(t, f.path, x.Rhs[i])
						}
					}
				case *ast.KeyValueExpr:
					if k, ok := x.Key.(*ast.Ident); ok && k.Name == "DialContext" {
						requireGuard(t, f.path, x.Value)
					}
				}
				return true
			})
		}
		// Package-level composite literals (e.g. var SafeDeliveryClient = &http.Client{...}).
		for _, d := range f.ast.Decls {
			if _, ok := d.(*ast.FuncDecl); ok {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if x, ok := n.(*ast.KeyValueExpr); ok {
					if k, ok := x.Key.(*ast.Ident); ok && k.Name == "DialContext" {
						requireGuard(t, f.path, x.Value)
					}
				}
				return true
			})
		}
	}
	for name := range outboundDialGuards {
		if !found[name] {
			t.Errorf("dial guard %s no longer exists; update outboundDialGuards", name)
		}
	}
	ratchet(t, "raw DialContext outside a guard", raw, rawDialAllowList)
}

func requireGuard(t *testing.T, path string, v ast.Expr) {
	t.Helper()
	if id, ok := v.(*ast.Ident); !ok || !outboundDialGuards[id.Name] {
		t.Errorf("%s: an HTTP client installs a DialContext that is not a shared SSRF guard", path)
	}
}

func callsIdent(body ast.Node, name string) bool {
	hit := false
	ast.Inspect(body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == name {
				hit = true
			}
		}
		return !hit
	})
	return hit
}

func callsSelector(body ast.Node, pkg, name string) bool {
	hit := false
	ast.Inspect(body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
					hit = true
				}
			}
		}
		return !hit
	})
	return hit
}
