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
		// Per-delivery fan-out, joined before the function returns; not a worker.
		"internal/app/webhook_delivery.go:deliverToWebhooks",
		// Test support: serves a bufconn gRPC server for handler tests.
		"internal/server/grpctest/harness.go:New",
	})
}
