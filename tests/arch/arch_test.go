// Package arch holds architecture tests: Go tests that check the import and
// ownership rules in docs/contributing/code-structure.md and
// tickets/10-architecture-consistency/TARGET-ARCHITECTURE.md (ARC-016).
//
// Each rule carries an allow-list of today's violations. The list may only
// shrink: a new violation fails, and so does an entry that no longer occurs,
// so fixing debt also deletes its entry.
package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/maintainerd/maintainerd-auth/"

// sourceFile is one parsed non-test Go file under internal/.
type sourceFile struct {
	pkg  string // import path relative to the module, e.g. "internal/oauth"
	path string // repo-relative file path
	ast  *ast.File
}

// repoRoot is two levels up from tests/arch.
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(filepath.Dir(wd))
}

// parseInternal parses every non-test, non-generated Go file under internal/.
func parseInternal(t *testing.T) []sourceFile {
	t.Helper()
	root := repoRoot(t)
	fset := token.NewFileSet()
	var files []sourceFile
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "gen" {
				return filepath.SkipDir // generated protobuf code
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		files = append(files, sourceFile{pkg: filepath.ToSlash(filepath.Dir(rel)), path: rel, ast: f})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// imports returns the module-internal packages f imports, module prefix removed.
func imports(f *ast.File) []string {
	var out []string
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if strings.HasPrefix(p, module) {
			out = append(out, strings.TrimPrefix(p, module))
		}
	}
	return out
}

// ratchet fails on every violation not allowed, and on every allowed entry
// that no longer occurs.
func ratchet(t *testing.T, rule string, got map[string]bool, allowed []string) {
	t.Helper()
	allow := map[string]bool{}
	for _, a := range allowed {
		allow[a] = true
	}
	var added, fixed []string
	for v := range got {
		if !allow[v] {
			added = append(added, v)
		}
	}
	for a := range allow {
		if !got[a] {
			fixed = append(fixed, a)
		}
	}
	sort.Strings(added)
	sort.Strings(fixed)
	for _, v := range added {
		t.Errorf("%s: new violation %q", rule, v)
	}
	for _, v := range fixed {
		t.Errorf("%s: %q no longer occurs; delete it from the allow-list", rule, v)
	}
}

// domainOf returns the domain package a path belongs to ("internal/oauth"), or
// "" for the composition root, transport and platform packages.
func domainOf(pkg string) string {
	parts := strings.Split(pkg, "/")
	if len(parts) < 2 || parts[0] != "internal" {
		return ""
	}
	switch parts[1] {
	case "app", "server", "platform":
		return ""
	}
	return "internal/" + parts[1]
}

// ARC-022: one component issues access tokens. Every flow calls it through an
// AccessTokenMinter port; nothing else may reach the JWT mint functions.
func TestOnlyTheMinterMintsAccessTokens(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg == "internal/platform/jwt" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "GenerateAccessToken") {
				got[f.path+": "+sel.Sel.Name] = true
			}
			return true
		})
	}
	ratchet(t, "only jwt.Minter mints access tokens", got, nil)
}

// R2: internal/platform/** is domain-agnostic; it imports no other internal
// package.
func TestPlatformImportsOnlyPlatform(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if !strings.HasPrefix(f.pkg, "internal/platform/") {
			continue
		}
		for _, imp := range imports(f.ast) {
			if strings.HasPrefix(imp, "internal/") && !strings.HasPrefix(imp, "internal/platform/") {
				got[f.pkg+" -> "+imp] = true
			}
		}
	}
	ratchet(t, "R2 platform is domain-agnostic", got, platformImportAllowList)
}

// kernel is the declared shared kernel of narrow ports a domain may import
// (R3), plus packages that are not domains.
var kernel = map[string]bool{
	"internal/auditlog":  true,
	"internal/authevent": true,
	"internal/event":     true,
	"internal/secpolicy": true,
	"internal/shared":    true,
}

// R3: a domain never imports a sibling domain; it declares a consumer
// interface in deps.go that internal/app satisfies.
func TestDomainsDoNotImportSiblings(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		from := domainOf(f.pkg)
		if from == "" {
			continue
		}
		for _, imp := range imports(f.ast) {
			to := domainOf(imp)
			if to == "" || to == from || kernel[to] {
				continue
			}
			got[from+" -> "+to] = true
		}
	}
	ratchet(t, "R3 no sibling-domain imports", got, siblingImportAllowList)
}

// R4: one Go struct maps one table; a TableName for table X exists only in the
// package that owns X.
func TestOneStructPerTable(t *testing.T) {
	owners := map[string]map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "TableName" || fn.Recv == nil || fn.Body == nil || len(fn.Body.List) != 1 {
				continue
			}
			ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				continue
			}
			lit, ok := ret.Results[0].(*ast.BasicLit)
			if !ok {
				continue
			}
			table, _ := strconv.Unquote(lit.Value)
			if owners[table] == nil {
				owners[table] = map[string]bool{}
			}
			owners[table][f.pkg] = true
		}
	}
	got := map[string]bool{}
	for table, pkgs := range owners {
		if len(pkgs) < 2 {
			continue
		}
		for pkg := range pkgs {
			got[table+" in "+pkg] = true
		}
	}
	ratchet(t, "R4 one struct per table", got, tableAllowList)
}

// DAT-012: a transaction opens with the request context, so a cancelled
// request stops its database work and otelgorm parents the spans to it. A
// `.Transaction(` call must be reached through `WithContext(...)` in the same
// receiver chain.
func TestTransactionsCarryContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && sel.Sel.Name == "Transaction" && !chainHasWithContext(sel.X) {
				got[f.path] = true
			}
			return true
		})
	}
	ratchet(t, "DAT-012 transactions carry ctx", got, txWithoutContextAllowList)
}

// DAT-012 / ARC-008: a repository method takes the request context first, so
// its queries run on db.WithContext(ctx): a cancelled request stops them and
// otelgorm parents their spans to the request. Checked on every exported method
// of a type or interface whose name ends in "Repository" (WithTx and DB only
// rebind the handle and run no query).
func TestRepositoryMethodsTakeContextFirst(t *testing.T) {
	got := map[string]bool{}
	isRepo := func(name string) bool { return strings.HasSuffix(strings.ToLower(name), "repository") }
	check := func(f sourceFile, typ, method string, ft *ast.FuncType) {
		if !ast.IsExported(method) || method == "WithTx" || method == "DB" {
			return
		}
		if ft.Params != nil && len(ft.Params.List) > 0 {
			if sel, ok := ft.Params.List[0].Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Context" {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "context" {
					return
				}
			}
		}
		got[f.pkg+"."+typ+"."+method] = true
	}
	for _, f := range parseInternal(t) {
		for _, d := range f.ast.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				if x.Recv == nil || len(x.Recv.List) == 0 {
					continue
				}
				rt := x.Recv.List[0].Type
				if s, ok := rt.(*ast.StarExpr); ok {
					rt = s.X
				}
				if ix, ok := rt.(*ast.IndexExpr); ok {
					rt = ix.X
				}
				if id, ok := rt.(*ast.Ident); ok && isRepo(id.Name) {
					check(f, id.Name, x.Name.Name, x.Type)
				}
			case *ast.GenDecl:
				for _, sp := range x.Specs {
					ts, ok := sp.(*ast.TypeSpec)
					if !ok || !isRepo(ts.Name.Name) {
						continue
					}
					if it, ok := ts.Type.(*ast.InterfaceType); ok {
						for _, m := range it.Methods.List {
							if ft, ok := m.Type.(*ast.FuncType); ok && len(m.Names) > 0 {
								check(f, ts.Name.Name, m.Names[0].Name, ft)
							}
						}
					}
				}
			}
		}
	}
	ratchet(t, "DAT-012 repository methods take ctx first", got, repoWithoutContextAllowList)
}

// chainHasWithContext reports whether a receiver such as s.db.WithContext(ctx),
// r.DB().WithContext(ctx) or database.Conn(ctx, db) binds ctx somewhere in its
// chain (Conn returns its handle already bound to ctx).
func chainHasWithContext(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok {
				return id.Name == "Conn"
			}
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			if sel.Sel.Name == "WithContext" || sel.Sel.Name == "Conn" {
				return true
			}
			e = sel.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		default:
			return false
		}
	}
}

// R9 (ARC-007): an error's own text never goes into a client response. Services
// return apperror kinds; resp.HandleServiceError and apperror.ToGRPCError map
// them through apperror.Classify, which keeps internal text in the log.
func TestResponsesDoNotEchoErrorText(t *testing.T) {
	writers := map[string]map[string]bool{
		"resp":     {"Error": true, "ErrorWithCode": true},
		"response": {"Error": true, "ErrorWithCode": true},
		"status":   {"Error": true, "Errorf": true},
	}
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || !writers[pkg.Name][sel.Sel.Name] {
				return true
			}
			for _, arg := range call.Args {
				if echoesErrorText(arg) {
					got[f.path] = true
				}
			}
			return true
		})
	}
	ratchet(t, "R9 responses do not echo err.Error()", got, errorEchoAllowList)
}

// echoesErrorText reports whether e contains a call x.Error() with no arguments.
func echoesErrorText(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && len(c.Args) == 0 {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Error" {
				found = true
			}
		}
		return !found
	})
	return found
}

// ARC-001 (AUN-002): security.CheckRateLimit* only READS a counter. A file that
// checks a throttle must also book attempts with security.RecordFailedAttempt,
// or the limit never trips.
func TestThrottleChecksAlsoRecord(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		if f.pkg == "internal/platform/security" {
			continue
		}
		var checks, records bool
		ast.Inspect(f.ast, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "security" {
				checks = checks || strings.HasPrefix(sel.Sel.Name, "CheckRateLimit")
				records = records || sel.Sel.Name == "RecordFailedAttempt"
			}
			return true
		})
		if checks && !records {
			got[f.path] = true
		}
	}
	ratchet(t, "throttle checks also record", got, nil)
}

// R18 (ARC-005): one definition per security rule. The password baseline and
// the claim-array parser are defined once, and every ValidateTenantAccess adapter delegates
// to tenancy.ActorAccess instead of carrying its own copy of the loop.
func TestSecurityRulesHaveOneDefinition(t *testing.T) {
	defined := map[string][]string{}
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil {
				continue
			}
			name := fn.Name.Name
			for _, rule := range []string{"DefaultPasswordPolicy", "StringSliceClaim"} {
				if strings.EqualFold(name, rule) {
					defined[rule] = append(defined[rule], f.pkg)
				}
			}
			if strings.HasPrefix(strings.ToLower(name), "validatetenantaccess") && !delegatesTenantAccess(fn) {
				got[f.path+": "+name+" does not delegate to tenancy.ActorAccess"] = true
			}
		}
	}
	for name, pkgs := range defined {
		sort.Strings(pkgs)
		if pkgs[0] != pkgs[len(pkgs)-1] {
			got[name+" defined in "+strings.Join(pkgs, ", ")] = true
		}
	}
	ratchet(t, "R18 one definition per security rule", got, nil)
}

// delegatesTenantAccess reports whether fn calls tenancy.ActorAccess or another
// validateTenantAccess* function (which the same rule then checks).
func delegatesTenantAccess(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		var name string
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			name = f.Sel.Name
		case *ast.Ident:
			name = f.Name
		}
		if name == "ActorAccess" || (name != fn.Name.Name && strings.HasPrefix(strings.ToLower(name), "validatetenantaccess")) {
			found = true
		}
		return !found
	})
	return found
}

// R13 (ARC-008): spans nest. A span started from a function's ctx parameter
// keeps the derived ctx (`ctx, span := tracer.Start(ctx, …)`) whenever ctx is
// read again in that function; `_, span :=` there leaves every later span and
// query without a parent. Domain packages name their tracer after the package,
// never the shared "service".
func TestSpansKeepTheirContext(t *testing.T) {
	got := map[string]bool{}
	for _, f := range parseInternal(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Tracer" && len(call.Args) == 1 {
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Value == `"service"` {
					got[f.path+`: otel.Tracer("service")`] = true
				}
			}
			return true
		})
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			params := map[string]bool{}
			for _, fld := range fn.Type.Params.List {
				for _, n := range fld.Names {
					params[n.Name] = true
				}
			}
			for _, st := range fn.Body.List {
				as, ok := st.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != 2 || len(as.Rhs) != 1 {
					continue
				}
				if blank, ok := as.Lhs[0].(*ast.Ident); !ok || blank.Name != "_" {
					continue
				}
				call, ok := as.Rhs[0].(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					continue
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Start" {
					continue
				}
				arg, ok := call.Args[0].(*ast.Ident)
				if ok && params[arg.Name] && readAfter(fn.Body, as.End(), arg.Name) {
					got[f.path+": "+fn.Name.Name+" drops its span's ctx"] = true
				}
			}
		}
	}
	ratchet(t, "R13 spans keep their ctx", got, nil)
}

// readAfter reports whether name is read in body after pos. Assignments to it
// and closures with their own parameter of that name do not count.
func readAfter(body *ast.BlockStmt, pos token.Pos, name string) bool {
	found := false
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			for _, fld := range x.Type.Params.List {
				for _, pn := range fld.Names {
					if pn.Name == name {
						return false
					}
				}
			}
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if _, ok := l.(*ast.Ident); !ok {
					ast.Inspect(l, visit)
				}
			}
			for _, r := range x.Rhs {
				ast.Inspect(r, visit)
			}
			return false
		case *ast.Ident:
			if x.Pos() > pos && x.Name == name {
				found = true
			}
		}
		return true
	}
	ast.Inspect(body, visit)
	return found
}
