package main

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestRunPatternIsAnchoredAndQuoted(t *testing.T) {
	re := regexp.MustCompile(runPattern([]string{"TestA", "TestA_B"}))
	for name, want := range map[string]bool{"TestA": true, "TestA_B": true, "TestAB": false, "XTestA": false, "TestA_B2": false} {
		if re.MatchString(name) != want {
			t.Errorf("%q matches = %v, want %v", name, !want, want)
		}
	}
}

func TestSelectionForLine(t *testing.T) {
	names := []string{"TestFast", "TestSlow", "TestOther", "TestNeedsState"}
	dur := []time.Duration{time.Second, 20 * time.Second, time.Second, time.Second}
	cover := []map[string]map[int]bool{
		{"a.go": {1: true, 2: true}},
		{"a.go": {2: true}, "b.go": {7: true}},
		{"b.go": {7: true}},
		nil,
	}
	s := newSelection(names, dur, cover, []bool{false, false, false, true})
	whole := 10 * time.Minute

	run, to, n := s.forLine("./a.go", 1, whole) // ./ prefix and none are the same file
	if n != 2 || run != runPattern([]string{"TestFast", "TestNeedsState"}) {
		t.Errorf("a.go:1 = %q (%d tests), want TestFast and the test that fails alone", run, n)
	}
	if to != minSelectedTimeout {
		t.Errorf("a.go:1 timeout = %s, want the %s floor", to, minSelectedTimeout)
	}
	run, to, n = s.forLine("a.go", 2, whole)
	if n != 3 || !strings.Contains(run, "TestSlow") || to != selectedSlack*22*time.Second {
		t.Errorf("a.go:2 = %q (%d tests), timeout %s, want 3 tests and 3x their 22s", run, n, to)
	}
	if run, to, n = s.forLine("b.go", 7, 40*time.Second); n != 3 || to != 40*time.Second {
		t.Errorf("b.go:7 = %q, %d tests, timeout %s, want the whole-package cap of 40s", run, n, to)
	}
	// A line no test is known to execute (init code) runs everything.
	if run, to, n = s.forLine("a.go", 99, whole); run != "" || n != 0 || to != whole {
		t.Errorf("unknown line = %q, %d, %s, want the whole package", run, n, to)
	}
	var none *selection
	if run, to, _ = none.forLine("a.go", 1, whole); run != "" || to != whole {
		t.Errorf("nil selection = %q, %s, want the whole package", run, to)
	}
}

// With -select every mutant runs only its covering tests and the verdicts are
// the ones the whole package gives.
func TestRunPackageSelectedVerdictsEqualWholePackage(t *testing.T) {
	miniModule(t,
		"package mini\n\nfunc Eq(a, b int) bool {\n\treturn a == b\n}\n\nfunc Loose(a int) int {\n\tx := a + 0\n\treturn x\n}\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\nfunc Never(a, b int) bool {\n\treturn a != b\n}\n",
		"package mini\n\nimport \"testing\"\n\nfunc TestEq(t *testing.T) {\n\tif !Eq(1, 1) || Eq(1, 2) {\n\t\tt.Fatal(\"x\")\n\t}\n\tif Loose(3) != 3 {\n\t\tt.Fatal(\"y\")\n\t}\n}\n\nfunc TestAdd(t *testing.T) {\n\tif Add(2, 3) != 5 {\n\t\tt.Fatal(\"z\")\n\t}\n}\n")
	old := selectTests
	t.Cleanup(func() { selectTests = old })
	verdicts := func(sel bool) map[string]string {
		selectTests = sel
		res, err := runPackage(".", "", 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, r := range res {
			out[r.File+":"+string(rune('0'+r.Line))+r.Op+r.From] = r.Verdict
		}
		return out
	}
	whole, selected := verdicts(false), verdicts(true)
	if len(whole) == 0 {
		t.Fatal("no mutants")
	}
	for k, v := range whole {
		if selected[k] != v {
			t.Errorf("%s: selected %s, whole package %s", k, selected[k], v)
		}
	}
}
