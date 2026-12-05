package arch

import (
	"go/ast"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// grpcHelperCopy names the request/response helpers platform/grpcutil owns.
var grpcHelperCopy = regexp.MustCompile(`(?i)^(\w*parse\w*uuid\w*|grpcuuid|\w*optional(str|string|email|phone)|\w*pagination(dto)?|\w*pageproto|resolvetenant(anduuid)?)$`)

// R11 / ARC-006: gRPC handlers parse UUIDs, resolve the request's tenant
// (with the tenant boundary), page and map optional strings through
// internal/platform/grpcutil, so one domain cannot drift from the
// others (the client service alone defaulted to 10 rows a page). No gRPC
// handler file may define its own copy. The list may only shrink.
func TestGRPCHandlersUseTheSharedHelpers(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		base := filepath.Base(f.path)
		if !strings.HasSuffix(base, "_grpc.go") && base != "grpc_helpers.go" {
			continue
		}
		for _, decl := range f.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && grpcHelperCopy.MatchString(fn.Name.Name) {
				got[f.path+":"+fn.Name.Name] = true
			}
		}
	}
	ratchet(t, "R11 gRPC helper copy", got, []string{})
}
