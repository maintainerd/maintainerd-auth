package config

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// envReaders are the calls that read a named environment variable or secret;
// the first argument is the variable name.
var envReaders = map[string]bool{
	"Getenv": true, "LookupEnv": true, "GetEnvOrDefault": true,
	"loadSecret": true, "LoadSecret": true, "LoadSecretString": true, "LoadSecretStringOptional": true,
	"GetSecret": true, "GetSecretString": true,
}

var envNamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)

// TestEnvironmentReferenceCoversCode fails when production code reads an
// environment variable that docs/contributing/environment-variables.md does
// not list (PLT-025): the reference drifted from the code more than once.
func TestEnvironmentReferenceCoversCode(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	doc, err := os.ReadFile(filepath.Join(root, "docs", "contributing", "environment-variables.md"))
	if err != nil {
		t.Fatalf("read env reference: %v", err)
	}
	documented := map[string]bool{}
	for _, m := range regexp.MustCompile("`([A-Z][A-Z0-9_]+)`").FindAllStringSubmatch(string(doc), -1) {
		documented[m[1]] = true
	}

	read := map[string]string{} // name -> first file reading it
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, perr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if perr != nil {
				return perr
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				name := ""
				switch fn := call.Fun.(type) {
				case *ast.Ident:
					name = fn.Name
				case *ast.SelectorExpr:
					name = fn.Sel.Name
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !envReaders[name] || !ok || lit.Kind != token.STRING {
					return true
				}
				if v, uerr := strconv.Unquote(lit.Value); uerr == nil && envNamePattern.MatchString(v) {
					if _, seen := read[v]; !seen {
						read[v] = path
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("scan %s: %v", dir, err)
		}
	}

	var missing []string
	for name, path := range read {
		if !documented[name] {
			missing = append(missing, name+" ("+path+")")
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("env var read in code but missing from docs/contributing/environment-variables.md: %s", m)
	}
	if len(read) < 20 {
		t.Fatalf("scanner found only %d env reads; the reader list is probably stale", len(read))
	}
}
