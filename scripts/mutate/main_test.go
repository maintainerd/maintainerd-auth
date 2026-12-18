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
	if got := runMutant(".", m, t.TempDir(), 0, 2*time.Second, nil); got != "TIMED OUT" {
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
