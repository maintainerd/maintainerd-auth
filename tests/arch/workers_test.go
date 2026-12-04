package arch

import (
	"go/ast"
	"strings"
	"testing"
)

// R19 / ARC-014: background workers have one lifecycle. They are built idle
// and started only from cmd/server/workers.go, so no constructor (New*) and no
// composition-root function may start a goroutine.
func TestNoGoroutineInConstructorsOrWiring(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		wiring := f.pkg == "internal/app"
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			if !wiring && !strings.HasPrefix(fn.Name.Name, "New") {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.GoStmt); ok {
					got[f.path+":"+fn.Name.Name] = true
				}
				return true
			})
		}
	}
	ratchet(t, "R19 goroutine in constructor or wiring", got, []string{
		// Test support: serves a bufconn gRPC server for handler tests.
		"internal/server/grpctest/harness.go:New",
	})
}

// R19 / ARC-014: a domain worker (an exported Start* function or a Run
// method) takes ctx first and blocks until it is cancelled; it never spawns
// its own goroutine, so cmd/server/workers.go can wait for it on shutdown.
func TestDomainWorkersBlockOnTheirContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if domainOf(f.pkg) == "" {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			worker := (fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Start")) || (fn.Recv != nil && fn.Name.Name == "Run")
			if !worker {
				continue
			}
			params := fn.Type.Params.List
			ctxFirst := false
			if len(params) > 0 {
				if sel, ok := params[0].Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Context" {
					ctxFirst = true
				}
			}
			if !ctxFirst {
				got[f.path+":"+fn.Name.Name+" does not take ctx first"] = true
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.GoStmt); ok {
					got[f.path+":"+fn.Name.Name+" spawns a goroutine"] = true
				}
				return true
			})
		}
	}
	ratchet(t, "R19 domain workers block on ctx", got, []string{
		// The Redis listener goroutine is joined (<-listening) before Run returns.
		"internal/event/write_gate.go:Run spawns a goroutine",
	})
}
