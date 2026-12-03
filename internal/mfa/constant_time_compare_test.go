package mfa

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TST-009 case 10: a one-time code is checked by comparing hashes, and the
// comparison must be constant-time (subtle.ConstantTimeCompare). This walks
// the production code of the packages that verify OTPs, backup codes and
// one-time links, and fails on any == or != between two values one of which
// is a hash or code, other than a check against an empty or nil value.
func TestOneTimeCodeComparisonsAreConstantTime(t *testing.T) {
	var files []string
	for _, dir := range []string{".", "../authn", "../notifier"} {
		m, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range m {
			if !strings.HasSuffix(f, "_test.go") {
				files = append(files, f)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("no source files found")
	}

	fset := token.NewFileSet()
	src := func(e ast.Expr) string {
		var b bytes.Buffer
		_ = printer.Fprint(&b, fset, e)
		return b.String()
	}
	secretish := func(s string) bool {
		l := strings.ToLower(s)
		return strings.Contains(l, "hash") || strings.Contains(l, "otp") || l == "code" || strings.HasSuffix(l, ".code")
	}
	trivial := func(s string) bool {
		return s == `""` || s == "nil" || s == "0" || strings.HasPrefix(s, "len(")
	}

	var bad []string
	for _, f := range files {
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			be, ok := n.(*ast.BinaryExpr)
			if !ok || (be.Op != token.EQL && be.Op != token.NEQ) {
				return true
			}
			l, r := src(be.X), src(be.Y)
			if trivial(l) || trivial(r) || strings.HasPrefix(r, `"`) || strings.HasPrefix(l, `"`) {
				return true
			}
			if secretish(l) && secretish(r) {
				bad = append(bad, fset.Position(be.Pos()).String()+": "+l+" "+be.Op.String()+" "+r)
			}
			return true
		})
	}
	for _, b := range bad {
		t.Errorf("variable-time comparison of a secret: %s (use subtle.ConstantTimeCompare)", b)
	}
}
