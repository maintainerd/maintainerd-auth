package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// maxWiringComplexity is the R25 ceiling for a function in a package that
// codecov.yml leaves out of coverage as "pure wiring".
const maxWiringComplexity = 5

// wiringPackages are the codecov.yml ignore entries justified as "no branching
// logic". The infra-dependent entries are covered by the integration tier.
var wiringPackages = []string{"cmd/server", "internal/app"}

// R25 / ARC-011: a package may stay out of coverage only while it holds no
// branching logic. Any wiring package still listed in codecov.yml's ignore has
// no function above cyclomatic complexity 5; a package that grows logic gets
// tests and leaves the ignore list instead.
func TestCoverageIgnoredWiringHasNoBranching(t *testing.T) {
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "codecov.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Ignore []string `yaml:"ignore"`
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	ignored := map[string]bool{}
	for _, p := range cfg.Ignore {
		ignored[strings.TrimSuffix(p, "/")] = true
	}
	got := map[string]bool{}
	for _, pkg := range wiringPackages {
		if !ignored[pkg] {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(root, pkg))
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(root, pkg, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				fname := fn.Name.Name
				if recv := receiverName(fn); recv != "" {
					fname = recv + "." + fname
				}
				if cc := cyclomatic(fn.Body); cc > maxWiringComplexity {
					got[pkg+"/"+name+": "+fname] = true
					t.Logf("%s/%s: %s cyclomatic %s", pkg, name, fname, strconv.Itoa(cc))
				}
			}
		}
	}
	ratchet(t, "R25 coverage-ignored wiring has no branching", got, wiringComplexityAllowList)
}
