package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMutants(t *testing.T) {
	src := []byte(`package p

// a == b in a comment
func f(a, b int) bool {
	s := "x != y"
	a += -b
	return a < b && s != ""
}
`)
	got := map[string]bool{}
	for _, m := range mutants("p.go", src) {
		got[m.Op+" "+m.From+">"+m.To] = true
		mutated := string(src[:m.offset]) + m.To + string(src[m.offset+m.length:])
		if strings.Count(mutated, "a == b in a comment") != 1 || strings.Count(mutated, `"x != y"`) != 1 {
			t.Fatalf("%v touched a comment or a string", m)
		}
	}
	for _, want := range []string{
		"remove-self-assignments +=>=", "invert-negatives ->",
		"conditionals-boundary <><=", "invert-logical &&>||", "conditionals-negation !=>==",
	} {
		if !got[want] {
			t.Errorf("missing mutant %q in %v", want, got)
		}
	}
}

func TestEfficacyAndWaivers(t *testing.T) {
	s := summarise("./p", []result{{Verdict: "KILLED"}, {Verdict: "TIMED OUT"}, {Verdict: "LIVED"}, {Verdict: "NOT COVERED"},
		{mutant: mutant{File: "p/x.go", Line: 3, Op: "invert-logical"}, Verdict: "LIVED"}}, map[string]bool{"p/x.go:3:invert-logical": true})
	if s.Killed != 2 || s.Lived != 1 || s.Waived != 1 || s.NotCovered != 1 {
		t.Fatalf("%+v", s)
	}
	if e := s.Efficacy(); e < 66.6 || e > 66.7 {
		t.Fatalf("efficacy %v", e)
	}
}

// A mutant that hangs ends by the test binary's own -timeout and is reported
// TIMED OUT (counted as killed), not left running.
func TestRunMutantTimesOutAHungTest(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("go.mod", "module hang\n\ngo 1.21\n")
	src := write("a.go", "package hang\n\nfunc Spin(n int) int {\n\tfor i := 0; i < n; i++ {\n\t}\n\treturn n\n}\n")
	write("a_test.go", "package hang\n\nimport \"testing\"\n\nfunc TestSpin(t *testing.T) {\n\tif Spin(3) != 3 {\n\t\tt.Fatal(\"x\")\n\t}\n}\n")
	srcBytes, _ := os.ReadFile(src)
	off := strings.Index(string(srcBytes), "i++")
	m := mutant{File: src, Line: 4, Op: "x", From: "i++", To: "i--", offset: off, length: 3}
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if got := runMutant(".", m, t.TempDir(), 0, testLimit{"", 2 * time.Second}, nil); got != "TIMED OUT" {
		t.Fatalf("hung mutant verdict = %s, want TIMED OUT", got)
	}
}

// A clone of the build cache shares its files (no disk cost) and keeps new
// entries out of the original, so mutant builds cannot grow the real cache.
func TestCloneCacheIsolatesNewEntries(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "clone")
	if err := os.MkdirAll(filepath.Join(src, "ab"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "ab", "entry-d"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cloneCache(src, dst); err != nil {
		t.Skip("hard links unavailable here:", err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "ab", "entry-d")); err != nil || string(b) != "x" {
		t.Fatalf("clone lost the entry: %q %v", b, err)
	}
	if err := os.WriteFile(filepath.Join(dst, "ab", "new-d"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(src, "ab", "new-d")); !os.IsNotExist(err) {
		t.Fatal("a new entry in the clone leaked into the original cache")
	}
	c := &mutantCache{dir: dst}
	c.close()
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("close left the clone behind")
	}
}

// miniModule writes a one-package module and chdirs into it.
func miniModule(t *testing.T, src, test string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module mini\n\ngo 1.21\n", "a.go": src, "a_test.go": test} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "a.go")
}

// A mutant whose test binary grows without bound is killed at the memory cap,
// long before its -timeout, and reported TIMED OUT.
func TestRunMutantStopsRunawayMemory(t *testing.T) {
	file := miniModule(t,
		"package mini\n\nfunc Grow(n int) [][]byte {\n\tvar out [][]byte\n\tfor i := 0; i < n; i++ {\n\t\tout = append(out, make([]byte, 1<<20))\n\t}\n\treturn out\n}\n",
		"package mini\n\nimport \"testing\"\n\nfunc TestGrow(t *testing.T) {\n\tif len(Grow(2)) != 2 {\n\t\tt.Fatal(\"x\")\n\t}\n}\n")
	src, _ := os.ReadFile(file)
	// i++ -> i--: the loop never ends and keeps allocating.
	m := mutant{File: file, Line: 5, Op: "x", From: "i++", To: "i--", offset: strings.Index(string(src), "i++"), length: 3}
	old := maxMutantRSS
	maxMutantRSS = 200 << 20
	t.Cleanup(func() { maxMutantRSS = old })
	start := time.Now()
	if got := runMutant(".", m, t.TempDir(), 0, testLimit{"", 5 * time.Minute}, nil); got != vTimedOut {
		t.Fatalf("verdict = %s, want %s", got, vTimedOut)
	}
	if time.Since(start) > time.Minute {
		t.Fatal("the memory cap did not stop the mutant before its timeout")
	}
}

// runPackage end to end: a killed, a lived, an uncovered and a non-compiling mutant.
func TestRunPackageVerdicts(t *testing.T) {
	miniModule(t,
		"package mini\n\nfunc Eq(a, b int) bool {\n\treturn a == b\n}\n\nfunc Loose(a int) int {\n\tx := a + 0\n\treturn x\n}\n\nfunc Never(a, b int) bool {\n\treturn a != b\n}\n",
		"package mini\n\nimport \"testing\"\n\nfunc TestEq(t *testing.T) {\n\tif !Eq(1, 1) || Eq(1, 2) {\n\t\tt.Fatal(\"x\")\n\t}\n\tif Loose(3) != 3 {\n\t\tt.Fatal(\"y\")\n\t}\n}\n")
	res, err := runPackage(".", "", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, r := range res {
		got[r.Verdict]++
	}
	if got[vKilled] == 0 || got[vLived] == 0 || got[vNotCovered] == 0 {
		t.Fatalf("verdicts = %v, want killed, lived and not covered all present", got)
	}
}

// The mutant cache hands out a clone environment and recycles it.
func TestMutantCacheEnvAndRotation(t *testing.T) {
	c := &mutantCache{dir: goCache() + "-mutate-test-" + t.Name()}
	t.Cleanup(c.close)
	env := c.env()
	if env == nil {
		t.Skip("hard links unavailable here")
	}
	found := false
	for _, e := range env {
		found = found || e == "GOCACHE="+c.dir
	}
	if !found {
		t.Fatal("env does not point GOCACHE at the clone")
	}
	c.runs = mutantsPerCache // next call re-clones
	if c.env() == nil {
		t.Fatal("rotation lost the clone")
	}
}

func TestParseShard(t *testing.T) {
	for in, want := range map[string][2]int{"": {1, 1}, "1/1": {1, 1}, "2/4": {2, 4}, "4/4": {4, 4}} {
		if a, b, err := parseShard(in); err != nil || a != want[0] || b != want[1] {
			t.Errorf("parseShard(%q) = %d,%d,%v", in, a, b, err)
		}
	}
	for _, in := range []string{"0/4", "5/4", "1/0", "x", "1", "1/x", "-1/2"} {
		if _, _, err := parseShard(in); err == nil {
			t.Errorf("parseShard(%q) accepted", in)
		}
	}
}

// The shards are disjoint and together are the whole stable mutant list, and
// the summed shard tallies equal the unsharded summary (waivers applied once).
func TestShardsUnionAndAggregateEqualUnsharded(t *testing.T) {
	var all []mutant
	for i := 0; i < 23; i++ {
		all = append(all, mutant{File: "p/x.go", Line: i + 1, Op: "conditionals-negation"})
	}
	verdicts := []string{vKilled, vLived, vNotCovered, vNotViable, vTimedOut, vKilled, vLived}
	verdict := func(m mutant) string { return verdicts[m.Line%len(verdicts)] }
	waived := map[string]bool{"p/x.go:6:conditionals-negation": true, "p/x.go:13:conditionals-negation": true}
	var whole []result
	for _, m := range all {
		whole = append(whole, result{mutant: m, Verdict: verdict(m)})
	}
	want := summarise("./p", whole, waived)
	if want.Lived == 0 || want.Waived == 0 {
		t.Fatalf("fixture needs lived and waived mutants: %+v", want)
	}
	for _, n := range []int{1, 2, 3, 4, 7, 30} {
		seen := map[int]int{}
		var parts []tally
		for i := 1; i <= n; i++ {
			var res []result
			for _, m := range shardOf(all, i, n) {
				seen[m.Line]++
				res = append(res, result{mutant: m, Verdict: verdict(m)})
			}
			tl := tallyOf("./p", res)
			tl.Shard, tl.Shards = i, n
			parts = append(parts, tl)
		}
		for _, m := range all {
			if seen[m.Line] != 1 {
				t.Fatalf("n=%d: mutant line %d in %d shards, want exactly 1", n, m.Line, seen[m.Line])
			}
		}
		merged, err := mergeTallies(parts)
		if err != nil || len(merged) != 1 {
			t.Fatalf("n=%d: %v %v", n, merged, err)
		}
		if got := merged[0].summarise(waived); got != want {
			t.Fatalf("n=%d: aggregate %+v, unsharded %+v", n, got, want)
		}
	}
}

func TestMergeTalliesRefusesAnIncompleteSet(t *testing.T) {
	a := tally{Package: "./p", Shard: 1, Shards: 3, Killed: 1}
	b := tally{Package: "./p", Shard: 3, Shards: 3, Killed: 1}
	if _, err := mergeTallies([]tally{a, b}); err == nil {
		t.Error("a missing shard was accepted")
	}
	if _, err := mergeTallies([]tally{a, a, b}); err == nil {
		t.Error("a duplicate shard was accepted")
	}
	if _, err := mergeTallies([]tally{a, {Package: "./p", Shard: 2, Shards: 2}, b}); err == nil {
		t.Error("shard counts that disagree were accepted")
	}
}
