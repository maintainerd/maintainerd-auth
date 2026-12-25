// Command mutate is the operator-level mutation tester for the security
// packages (TST-020 cases 1, 3-6). gremlins cannot be installed at a pinned,
// verified version here, so this does the same job with the standard library:
// it tokenises each non-test file with go/scanner (comments and strings are
// never touched), applies one operator change at a time, and runs the
// package's tests against the mutant with `go test -overlay` (the working tree
// is never edited).
//
//	go run ./scripts/mutate ./internal/platform/dpop ./internal/platform/crypto
//	go run ./scripts/mutate -diff origin/main ./internal/...        # PR mode
//	go run ./scripts/mutate -gate docs/testing/mutation-baseline.md ./internal/platform/dpop
//	go run ./scripts/mutate -write docs/testing/mutation-baseline.md ./internal/platform/dpop
//
// A slow package can be split over several jobs: -shard i/n (1-based) keeps
// every n-th mutant of the stable mutant list and -json writes the shard's raw
// counts; -aggregate then sums the files of all n shards of each package and
// applies the waivers, -gate and -write once, exactly as one unsharded run would.
//
//	go run ./scripts/mutate -shard 1/4 -json shard-1.json ./internal/iam   # and 2/4, 3/4, 4/4
//	go run ./scripts/mutate -aggregate -gate docs/testing/mutation-baseline.md shard-*.json
//
// Verdicts: KILLED (a test failed), LIVED (all passed), NOT COVERED (no test
// runs the line, so the mutant is not run), NOT VIABLE (does not compile),
// TIMED OUT (counted as killed, like gremlins). Efficacy is
// killed / (killed + lived); a LIVED mutant listed in the waiver file is
// reported but not counted.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// operators is the enabled operator set (case 4), keyed by gremlins' names.
var operators = map[string]map[token.Token]token.Token{
	"conditionals-negation": {token.EQL: token.NEQ, token.NEQ: token.EQL},
	"conditionals-boundary": {token.LSS: token.LEQ, token.LEQ: token.LSS, token.GTR: token.GEQ, token.GEQ: token.GTR},
	"invert-logical":        {token.LAND: token.LOR, token.LOR: token.LAND},
	"increment-decrement":   {token.INC: token.DEC, token.DEC: token.INC},
	"arithmetic-base":       {token.ADD: token.SUB, token.SUB: token.ADD, token.MUL: token.QUO, token.QUO: token.MUL, token.REM: token.MUL},
	"remove-self-assignments": {token.ADD_ASSIGN: token.ASSIGN, token.SUB_ASSIGN: token.ASSIGN,
		token.MUL_ASSIGN: token.ASSIGN, token.QUO_ASSIGN: token.ASSIGN, token.OR_ASSIGN: token.ASSIGN, token.AND_ASSIGN: token.ASSIGN},
	// invert-negatives: a unary minus is dropped (handled in mutants()).
	"invert-negatives": {},
}

// Verdicts of one mutant.
const (
	vKilled     = "KILLED"
	vLived      = "LIVED"
	vNotCovered = "NOT COVERED"
	vNotViable  = "NOT VIABLE"
	vTimedOut   = "TIMED OUT"
)

type mutant struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Op     string `json:"op"`
	From   string `json:"from"`
	To     string `json:"to"`
	offset int
	length int
}

type result struct {
	mutant
	Verdict string `json:"verdict"`
}

func main() {
	diff := flag.String("diff", "", "only mutate lines changed since this git revision")
	gate := flag.String("gate", "", "fail when a package's efficacy drops below its row in this baseline file")
	write := flag.String("write", "", "write the per-package summary to this baseline file")
	waivers := flag.String("waivers", "scripts/mutation-waivers.txt", "file:line:operator entries whose LIVED mutant is an accepted equivalent")
	shardFlag := flag.String("shard", "", "run only shard i/n (1-based) of each package's mutants; needs -json, and the verdict comes from -aggregate")
	jsonOut := flag.String("json", "", "write the raw per-package counts of this run to this file (for -aggregate)")
	flag.BoolVar(&selectTests, "select", true, "run only the tests that execute a mutant's line (measured once per test); -select=false reruns the whole package for every mutant")
	flag.BoolVar(&confirmLived, "confirm", true, "with -select, rerun a mutant that survived its covering tests against the whole package before it counts as LIVED (a test that does not run the line can still see it through shared state); -confirm=false is for a package whose whole-package run is too slow for that (internal/oauth)")
	aggregate := flag.Bool("aggregate", false, "the arguments are -json files of every shard of each package: sum them and report")
	flag.Parse()

	shard, shards, err := parseShard(*shardFlag)
	must(err)
	if shards > 1 && (*jsonOut == "" || *gate != "" || *write != "") {
		must(fmt.Errorf("-shard needs -json and cannot be combined with -gate or -write: a shard is a partial result, use -aggregate"))
	}

	waived := readWaivers(*waivers)
	var tallies []tally
	failed := false
	if *aggregate {
		var err error
		tallies, err = readTallies(flag.Args())
		must(err)
		if tallies, err = mergeTallies(tallies); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	} else {
		tallies, failed = runAll(expand(flag.Args()), *diff, shard, shards)
		if *jsonOut != "" {
			b, err := json.MarshalIndent(tallies, "", "  ")
			must(err)
			must(os.WriteFile(*jsonOut, append(b, '\n'), 0o600))
		}
		if shards > 1 { // a partial result is not reported as a verdict
			if failed {
				os.Exit(1)
			}
			return
		}
	}
	var rows []summary
	for _, t := range tallies {
		s := t.summarise(waived)
		rows = append(rows, s)
		fmt.Printf("%-40s killed %4d  lived %3d  not covered %4d  not viable %3d  efficacy %5.1f%%\n",
			t.Package, s.Killed, s.Lived, s.NotCovered, s.NotViable, s.Efficacy())
	}
	if *write != "" { // shortcut: rewrites the whole file, so -write every baselined package in one run; merge rows if that gets slow
		must(os.WriteFile(*write, []byte(baselineMarkdown(rows)), 0o600))
	}
	if *gate != "" && !gateOK(rows, *gate) {
		failed = true
	}
	if failed {
		os.Exit(1)
	}
}

// gateOK reports whether every package with a baseline row is at or above it.
func gateOK(rows []summary, path string) bool {
	ok := true
	base := readBaseline(path)
	for _, s := range rows {
		if want, found := base[s.Package]; found && s.Efficacy()+0.05 < want {
			fmt.Printf("GATE %s: efficacy %.1f%% fell below the baseline %.1f%%\n", s.Package, s.Efficacy(), want)
			ok = false
		}
	}
	return ok
}

// runAll mutates each package (or its shard of it); failed is true when a
// package's own tests fail.
func runAll(pkgs []string, diff string, shard, shards int) (tallies []tally, failed bool) {
	for _, pkg := range pkgs {
		res, err := runPackage(pkg, diff, shard, shards)
		if err != nil {
			fmt.Fprintln(os.Stderr, pkg+":", err)
			failed = true
			continue
		}
		t := tallyOf(pkg, res)
		if shards > 1 {
			t.Shard, t.Shards = shard, shards
		}
		tallies = append(tallies, t)
	}
	return tallies, failed
}

// expand turns ./internal/... style patterns into package directories.
func expand(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out, err := exec.CommandContext(context.Background(), "go", append([]string{"list", "-f", "{{.Dir}}"}, args...)...).Output() // #nosec G204 -- developer tool: runs the go toolchain on package paths the developer passed
	must(err)
	wd, _ := os.Getwd()
	var pkgs []string
	for _, dir := range strings.Fields(string(out)) {
		rel, _ := filepath.Rel(wd, dir)
		pkgs = append(pkgs, "./"+rel)
	}
	return pkgs
}

func runPackage(pkg, diffRev string, shard, shards int) ([]result, error) {
	files, _ := filepath.Glob(filepath.Join(pkg, "*.go"))
	var ms []mutant
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f) // #nosec G304 -- developer tool: reads repo source files and coverage profiles it located itself
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(src), "Code generated") {
			continue
		}
		changed := changedLines(f, diffRev)
		for _, m := range mutants(f, src) {
			if changed == nil || changed[m.Line] {
				ms = append(ms, m)
			}
		}
	}
	ms = shardOf(ms, shard, shards)
	if len(ms) == 0 {
		return nil, nil
	}
	covered, timeout, err := coverage(pkg)
	if err != nil {
		return nil, err
	}
	var sel *selection
	if selectTests {
		if sel, err = perTestCoverage(pkg); err != nil {
			return nil, err
		}
	}
	tmp, err := os.MkdirTemp("", "mutate")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	cache := &mutantCache{dir: goCache() + "-mutate-" + strconv.Itoa(os.Getpid())} // beside the real cache: same filesystem, so hard links work
	defer cache.close()
	pr := &pkgRun{pkg: pkg, covered: covered, sel: sel, whole: timeout, tmp: tmp, cache: cache, st: newRunStats()}
	res := make([]result, 0, len(ms))
	for i, m := range ms {
		res = append(res, pr.mutate(m, i))
	}
	fmt.Println(pr.st.report(pkg))
	return res, nil
}

// pkgRun is what every mutant of one package's run shares.
type pkgRun struct {
	pkg     string
	covered map[string]map[int]bool
	sel     *selection    // nil: the whole package for every mutant
	whole   time.Duration // -timeout of a whole-package run
	tmp     string
	cache   *mutantCache
	st      *runStats
}

// mutate gives one mutant its verdict (NOT COVERED without running it).
func (p *pkgRun) mutate(m mutant, i int) result {
	r := result{mutant: m}
	if !p.covered[m.File][m.Line] {
		r.Verdict = vNotCovered
		return r
	}
	begin := time.Now()
	run, to, n := p.sel.forLine(m.File, m.Line, p.whole)
	r.Verdict = runMutant(p.pkg, m, p.tmp, i, testLimit{run, to}, p.cache.env())
	if r.Verdict == vLived && run != "" && confirmLived {
		r.Verdict = runMutant(p.pkg, m, p.tmp, i, testLimit{"", p.whole}, p.cache.env())
		p.st.confirmed++
	}
	p.st.add(r.Verdict, time.Since(begin), n)
	if r.Verdict == vLived {
		fmt.Printf("  LIVED %s:%d %s %s -> %s\n", m.File, m.Line, m.Op, m.From, m.To)
	}
	return r
}

// mutants lists every operator change in one file.
func mutants(file string, src []byte) []mutant {
	fset := token.NewFileSet()
	tf := fset.AddFile(file, -1, len(src))
	var s scanner.Scanner
	s.Init(tf, src, nil, 0)
	var out []mutant
	prev := token.ILLEGAL
	for {
		pos, tok, _ := s.Scan()
		if tok == token.EOF {
			break
		}
		off := tf.Offset(pos)
		for op, table := range operators {
			if to, ok := table[tok]; ok {
				out = append(out, mutant{File: file, Line: tf.Line(pos), Op: op, From: tok.String(), To: to.String(), offset: off, length: len(tok.String())})
			}
		}
		// A minus with no operand before it is unary.
		if tok == token.SUB && (prev == token.LPAREN || prev == token.ASSIGN || prev == token.DEFINE || prev == token.COMMA ||
			prev == token.RETURN || prev == token.COLON || prev == token.LBRACK || prev.IsOperator() && prev != token.RPAREN && prev != token.RBRACK && prev != token.RBRACE) {
			out = append(out, mutant{File: file, Line: tf.Line(pos), Op: "invert-negatives", From: "-", To: "", offset: off, length: 1})
		}
		prev = tok
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].offset < out[j].offset || out[i].offset == out[j].offset && out[i].Op < out[j].Op
	})
	return out
}

// coverage runs the package's tests once: the lines they execute, and a
// mutant timeout of 3x their duration (at least 60 s).
func coverage(pkg string) (map[string]map[int]bool, time.Duration, error) {
	prof, err := os.CreateTemp("", "cover")
	if err != nil {
		return nil, 0, err
	}
	_ = prof.Close()
	defer func() { _ = os.Remove(prof.Name()) }()
	start := time.Now()
	out, err := exec.CommandContext(context.Background(), "go", "test", "-count=1", "-p", "1", "-coverprofile", prof.Name(), pkg).CombinedOutput() // #nosec G204 -- developer tool: runs the go toolchain on package paths the developer passed
	if err != nil {
		return nil, 0, fmt.Errorf("the unmutated tests fail:\n%s", out)
	}
	timeout := max(3*time.Since(start), 60*time.Second)
	fmt.Printf("%s: the whole package's tests (-p 1, with coverage) took %s\n", pkg, time.Since(start).Round(time.Second))
	f, err := os.Open(prof.Name())
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }()
	covered, err := parseProfile(f)
	if err != nil {
		return nil, 0, err
	}
	// Keys as runPackage sees them: ./internal/... → internal/...
	norm := map[string]map[int]bool{}
	for k, v := range covered {
		norm["./"+k] = v
		norm[k] = v
	}
	return norm, timeout, nil
}

// parseProfile reads a cover profile: file (module path removed) -> executed lines.
func parseProfile(r io.Reader) (map[string]map[int]bool, error) {
	mod, _ := exec.CommandContext(context.Background(), "go", "list", "-m").Output()
	module := strings.TrimSpace(string(mod)) + "/"
	covered := map[string]map[int]bool{}
	block := regexp.MustCompile(`^(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$`)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		m := block.FindStringSubmatch(sc.Text())
		if m == nil || m[4] == "0" {
			continue
		}
		file := strings.TrimPrefix(m[1], module)
		from, _ := strconv.Atoi(m[2])
		to, _ := strconv.Atoi(m[3])
		if covered[file] == nil {
			covered[file] = map[int]bool{}
		}
		for l := from; l <= to; l++ {
			covered[file][l] = true
		}
	}
	return covered, sc.Err()
}

// testLimit bounds one mutant's test run: run is a -run pattern (empty: every
// test) limiting it to the tests that execute the mutant's line, timeout the
// test binary's -timeout.
type testLimit struct {
	run     string
	timeout time.Duration
}

func runMutant(pkg string, m mutant, tmp string, i int, lim testLimit, env []string) string {
	timeout := lim.timeout
	src, err := os.ReadFile(m.File)
	must(err)
	mutated := string(src[:m.offset]) + m.To + string(src[m.offset+m.length:])
	path := filepath.Join(tmp, fmt.Sprintf("m%d_%s", i, filepath.Base(m.File)))
	must(os.WriteFile(path, []byte(mutated), 0o600)) //nolint:gosec // G703: developer tool; paths come from the local checkout
	abs, _ := filepath.Abs(m.File)
	overlay := filepath.Join(tmp, fmt.Sprintf("m%d.json", i))
	b, _ := json.Marshal(map[string]map[string]string{"Replace": {abs: path}})
	must(os.WriteFile(overlay, b, 0o600))
	defer func() { _ = os.Remove(path); _ = os.Remove(overlay) }()
	// -vet=off: a vet complaint about the mutant is not a test kill.
	// -timeout makes the test binary stop itself: killing only `go test` on a hung
	// mutant leaves the binary spinning, and enough of them starve the runner
	// (the nightly mfa job died with "runner received a shutdown signal").
	args := []string{"test", "-overlay", overlay, "-count=1", "-p", "1", "-vet=off", "-failfast", "-timeout", timeout.String()}
	if lim.run != "" {
		args = append(args, "-run", lim.run)
	}
	cmd := exec.CommandContext(context.Background(), "go", append(args, pkg)...) // #nosec G204 -- developer tool: runs the go toolchain on package paths the developer passed
	cmd.Env = env
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	own(cmd) // its own process group, so the whole tree (go, compile, link, test binary) can be stopped together
	if err := cmd.Start(); err != nil {
		return vNotViable
	}
	done := make(chan struct{})
	go func() { err = cmd.Wait(); close(done) }()
	backstop := time.After(timeout + time.Minute) // the binary's own -timeout fires first
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
wait:
	for {
		select {
		case <-done:
			break wait
		case <-backstop:
			stopTree(cmd)
			<-done
			return vTimedOut
		case <-tick.C:
			// A mutant can allocate without bound (a loop that never ends its
			// appends): -timeout does not bound memory, and one such binary takes
			// the whole runner down. Over the cap it is killed, which counts as a
			// kill, as a hang does.
			if treeRSS(cmd) > maxMutantRSS {
				stopTree(cmd)
				<-done
				return vTimedOut
			}
		}
	}
	out := buf.Bytes()
	switch {
	case err == nil:
		return vLived
	case strings.Contains(string(out), "panic: test timed out after"):
		return vTimedOut
	case strings.Contains(string(out), "[build failed]") || strings.Contains(string(out), "[setup failed]"):
		return vNotViable
	default:
		return vKilled
	}
}

// changedLines is nil (every line) without a revision, else the lines of file
// added or changed since rev.
func changedLines(file, rev string) map[int]bool {
	if rev == "" {
		return nil
	}
	out, _ := exec.CommandContext(context.Background(), "git", "diff", "-U0", rev, "--", file).Output() //nolint:gosec // G204: developer tool; runs git diff on the local checkout
	lines := map[int]bool{}
	hunk := regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)
	for _, l := range strings.Split(string(out), "\n") {
		m := hunk.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		for i := start; i < start+n; i++ {
			lines[i] = true
		}
	}
	return lines
}

type summary struct {
	Package                                      string
	Killed, Lived, Waived, NotCovered, NotViable int
}

func (s summary) Efficacy() float64 {
	if s.Killed+s.Lived == 0 {
		return 100
	}
	return 100 * float64(s.Killed) / float64(s.Killed+s.Lived)
}

func summarise(pkg string, res []result, waived map[string]bool) summary {
	return tallyOf(pkg, res).summarise(waived)
}

// tally is the raw, waiver-free outcome of a run (or one shard of it): the
// counts plus the key of every LIVED mutant, so the waivers can be applied
// once, after the shards are summed.
type tally struct {
	Package    string   `json:"package"`
	Shard      int      `json:"shard"`  // 1-based; 0 when the run was not sharded
	Shards     int      `json:"shards"` // 0 when the run was not sharded
	Killed     int      `json:"killed"` // includes TIMED OUT
	NotCovered int      `json:"not_covered"`
	NotViable  int      `json:"not_viable"`
	Lived      []string `json:"lived"` // file:line:operator of each LIVED mutant
}

func tallyOf(pkg string, res []result) tally {
	t := tally{Package: pkg}
	for _, r := range res {
		switch r.Verdict {
		case vKilled, vTimedOut:
			t.Killed++
		case vLived:
			t.Lived = append(t.Lived, fmt.Sprintf("%s:%d:%s", strings.TrimPrefix(r.File, "./"), r.Line, r.Op))
		case vNotCovered:
			t.NotCovered++
		case vNotViable:
			t.NotViable++
		}
	}
	return t
}

func (t tally) summarise(waived map[string]bool) summary {
	s := summary{Package: t.Package, Killed: t.Killed, NotCovered: t.NotCovered, NotViable: t.NotViable}
	for _, k := range t.Lived {
		if waived[k] {
			s.Waived++
		} else {
			s.Lived++
		}
	}
	return s
}

// parseShard reads "i/n" (1-based i); the empty string is one shard of one.
func parseShard(v string) (shard, shards int, err error) {
	if v == "" {
		return 1, 1, nil
	}
	a, b, ok := strings.Cut(v, "/")
	shard, e1 := strconv.Atoi(a)
	shards, e2 := strconv.Atoi(b)
	if !ok || e1 != nil || e2 != nil || shards < 1 || shard < 1 || shard > shards {
		return 0, 0, fmt.Errorf("-shard %q: want i/n with 1 <= i <= n", v)
	}
	return shard, shards, nil
}

// shardOf keeps the mutants whose index in the stable list is shard-1 modulo
// shards: the shards are disjoint and their union is the whole list.
func shardOf(ms []mutant, shard, shards int) []mutant {
	if shards <= 1 {
		return ms
	}
	var out []mutant
	for i, m := range ms {
		if i%shards == shard-1 {
			out = append(out, m)
		}
	}
	return out
}

func readTallies(files []string) ([]tally, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("-aggregate: no shard files given")
	}
	var all []tally
	for _, f := range files {
		b, err := os.ReadFile(f) // #nosec G304 -- developer tool: reads the shard files the developer passed
		if err != nil {
			return nil, err
		}
		var ts []tally
		if err := json.Unmarshal(b, &ts); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		all = append(all, ts...)
	}
	return all, nil
}

// mergeTallies sums the shards of each package, in order of first appearance.
// It refuses a package whose shards are not exactly 1..n, once each: a missing
// shard would otherwise pass the gate on a fraction of the mutants.
func mergeTallies(ts []tally) ([]tally, error) {
	var order []string
	by := map[string][]tally{}
	for _, t := range ts {
		if _, ok := by[t.Package]; !ok {
			order = append(order, t.Package)
		}
		by[t.Package] = append(by[t.Package], t)
	}
	var out []tally
	for _, pkg := range order {
		parts := by[pkg]
		n := max(parts[0].Shards, 1)
		seen := map[int]bool{}
		m := tally{Package: pkg}
		for _, p := range parts {
			if max(p.Shards, 1) != n || seen[max(p.Shard, 1)] || max(p.Shard, 1) > n {
				return nil, fmt.Errorf("%s: inconsistent or duplicate shard files", pkg)
			}
			seen[max(p.Shard, 1)] = true
			m.Killed += p.Killed
			m.NotCovered += p.NotCovered
			m.NotViable += p.NotViable
			m.Lived = append(m.Lived, p.Lived...)
		}
		if len(seen) != n {
			return nil, fmt.Errorf("%s: have %d of %d shards", pkg, len(seen), n)
		}
		out = append(out, m)
	}
	return out, nil
}

func readWaivers(path string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(path) // #nosec G304 -- developer tool: reads repo source files and coverage profiles it located itself
	if err != nil {
		return out
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out[strings.Fields(l)[0]] = true
	}
	return out
}

const baselineHeader = "| Package | Killed | Lived | Waived | Not covered | Not viable | Efficacy |"

func baselineMarkdown(rows []summary) string {
	var b strings.Builder
	b.WriteString("# Mutation baseline\n\nGenerated by `go run ./scripts/mutate -write docs/testing/mutation-baseline.md <packages>` (TST-020).\n")
	b.WriteString("Efficacy = killed / (killed + lived). The nightly job fails when a package drops below its row; raise a row when its efficacy improves.\n\n")
	b.WriteString(baselineHeader + "\n|---|---|---|---|---|---|---|\n")
	for _, s := range rows {
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %.1f%% |\n", s.Package, s.Killed, s.Lived, s.Waived, s.NotCovered, s.NotViable, s.Efficacy())
	}
	return b.String()
}

func readBaseline(path string) map[string]float64 {
	b, err := os.ReadFile(path) // #nosec G304 -- developer tool: reads repo source files and coverage profiles it located itself
	must(err)
	out := map[string]float64{}
	for _, l := range strings.Split(string(b), "\n") {
		cells := strings.Split(l, "|")
		if len(cells) < 9 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "./") {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(cells[7]), "%"), 64)
		if err == nil {
			out[strings.TrimSpace(cells[1])] = v
		}
	}
	return out
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// mutantsPerCache bounds the build cache the mutants write to. Every mutant
// compiles a new variant of the package under test, and Go keeps each one in
// GOCACHE for good, so a package with thousands of mutants fills the runner's
// disk and the job dies with "The runner has received a shutdown signal".
const mutantsPerCache = 40

// maxMutantRSS caps the resident memory of one mutant's `go test` tree (the
// linker alone peaks near 600 MiB; a healthy test binary stays far below the
// rest), well under the 7 GiB of a GitHub-hosted runner.
var maxMutantRSS int64 = 2 << 30

// mutantCache gives the mutants a throwaway GOCACHE: a hard-link clone of the
// real, warm one (no disk cost, nothing recompiled), thrown away and re-cloned
// every mutantsPerCache mutants, so the variants never pile up. When the clone
// cannot be made (another filesystem, no hard links) the mutants share the real
// cache, as before.
type mutantCache struct {
	dir  string
	runs int
	ok   bool
}

func (c *mutantCache) env() []string {
	if c.runs%mutantsPerCache == 0 {
		c.close()
		c.ok = cloneCache(goCache(), c.dir) == nil
		if !c.ok {
			_ = os.RemoveAll(c.dir)
		}
	}
	c.runs++
	if !c.ok {
		return nil
	}
	return append(os.Environ(), "GOCACHE="+c.dir)
}

func (c *mutantCache) close() { _ = os.RemoveAll(c.dir) }

func goCache() string {
	out, err := exec.CommandContext(context.Background(), "go", "env", "GOCACHE").Output()
	must(err)
	return strings.TrimSpace(string(out))
}

// cloneCache hard-links every file of src into dst, which must be on the same
// filesystem; the cache is write-once, so a link is as good as a copy.
func cloneCache(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o700)
		}
		return os.Link(path, filepath.Join(dst, rel)) // #nosec G122 -- developer tool linking the caller's own Go build cache; a symlink there is not an attacker's
	})
}
