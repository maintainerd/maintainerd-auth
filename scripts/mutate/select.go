package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// selectTests is the -select flag: each mutant runs only the tests that execute
// its line, not the whole package.
//
// Why: a mutant needs the package's tests only where they can see it. The
// internal/oauth tests take ~75 s as a whole (two tests alone ~28 s), every
// surviving mutant paid all of it and a looping one paid 3x of it, so 16 shards
// of ~100 mutants each still hit the 60 minute limit; the cost per shard is
// mutants x whole-package time, which more shards do not shrink.
var selectTests = true

// confirmLived is the -confirm flag: a mutant that no covering test kills is
// rerun against the whole package before it is reported LIVED. A test that does
// not execute the mutated line can still observe it through shared state (a
// package-level flag the line sets, say), and the whole-package run is the
// verdict the baselines were measured with. Killed mutants stay as they are: a
// kill by a subset of the tests is a kill by the package.
var confirmLived = true

const (
	minSelectedTimeout = 30 * time.Second // floor of a selected mutant's -timeout
	selectedSlack      = 3                // a selected mutant may take this many times its tests' measured time
	perTestRunLimit    = "10m"            // -test.timeout of one test run alone
)

// selection maps each line of the package to the top-level tests that execute it.
type selection struct {
	names  []string
	dur    []time.Duration
	lines  map[string]map[int][]int // file (no ./) -> line -> test indexes
	always []int                    // tests that fail when run alone: run with every mutant
}

// forLine returns the -run pattern, the -timeout and the number of tests for a
// mutant on file:line. No selection (nil, or a line no single test is known to
// execute, e.g. one run only by init code) gives "" and the whole-package timeout.
func (s *selection) forLine(file string, line int, whole time.Duration) (run string, timeout time.Duration, n int) {
	if s == nil {
		return "", whole, 0
	}
	idx := s.lines[strings.TrimPrefix(file, "./")][line]
	if len(idx) == 0 {
		return "", whole, 0
	}
	set := map[int]bool{}
	for _, i := range idx {
		set[i] = true
	}
	for _, i := range s.always {
		set[i] = true
	}
	var picked []int
	for i := range set {
		picked = append(picked, i)
	}
	sort.Ints(picked)
	var sum time.Duration
	names := make([]string, len(picked))
	for k, i := range picked {
		names[k] = s.names[i]
		sum += s.dur[i]
	}
	return runPattern(names), min(max(selectedSlack*sum, minSelectedTimeout), whole), len(picked)
}

// runPattern is the anchored -run pattern of exactly these tests.
func runPattern(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = regexp.QuoteMeta(n)
	}
	return "^(" + strings.Join(q, "|") + ")$"
}

// newSelection builds the line index from each test's executed lines.
func newSelection(names []string, dur []time.Duration, covered []map[string]map[int]bool, failed []bool) *selection {
	s := &selection{names: names, dur: dur, lines: map[string]map[int][]int{}}
	for i, c := range covered {
		if failed[i] {
			s.always = append(s.always, i)
		}
		for file, ls := range c {
			if s.lines[file] == nil {
				s.lines[file] = map[int][]int{}
			}
			for l := range ls {
				s.lines[file][l] = append(s.lines[file][l], i)
			}
		}
	}
	return s
}

// perTestCoverage compiles the package's tests once with coverage and runs
// every top-level test (and example) alone, which tells what each one executes.
// A test that fails alone depends on another one's state: it is always run.
func perTestCoverage(pkg string) (*selection, error) {
	dir, err := os.MkdirTemp("", "mutate-pertest")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	start := time.Now()
	bin := filepath.Join(dir, "pkg.test")
	out, err := exec.CommandContext(context.Background(), "go", "test", "-c", "-cover", "-o", bin, pkg).CombinedOutput() // #nosec G204 -- developer tool: runs the go toolchain on package paths the developer passed
	if err != nil {
		return nil, fmt.Errorf("building the coverage test binary:\n%s", out)
	}
	wd, _ := os.Getwd()
	pkgDir, _ := filepath.Abs(filepath.Join(wd, pkg))
	list, err := exec.CommandContext(context.Background(), bin, "-test.list", ".").Output() // #nosec G204 -- the binary this function just built
	if err != nil {
		return nil, fmt.Errorf("listing tests: %w", err)
	}
	var names []string
	for _, n := range strings.Fields(string(list)) {
		if strings.HasPrefix(n, "Test") || strings.HasPrefix(n, "Example") {
			names = append(names, n)
		}
	}
	dur := make([]time.Duration, len(names))
	covered := make([]map[string]map[int]bool, len(names))
	failed := make([]bool, len(names))
	prof := filepath.Join(dir, "cover.out")
	nfail := 0
	for i, n := range names {
		_ = os.Remove(prof)
		t0 := time.Now()
		cmd := exec.CommandContext(context.Background(), bin, "-test.run", "^"+regexp.QuoteMeta(n)+"$", "-test.count=1", "-test.timeout", perTestRunLimit, "-test.coverprofile", prof) // #nosec G204 -- the binary this function just built
		cmd.Dir = pkgDir
		err := cmd.Run()
		dur[i] = time.Since(t0)
		if err != nil {
			failed[i] = true
			nfail++
		}
		f, e := os.Open(prof) // #nosec G304 -- developer tool: reads the profile this function just had the test binary write
		if e == nil {
			covered[i], _ = parseProfile(f)
			_ = f.Close()
		}
	}
	fmt.Printf("%s: %d tests run one by one for their coverage in %s; %d fail alone and run with every mutant\n", pkg, len(names), time.Since(start).Round(time.Second), nfail)
	return newSelection(names, dur, covered, failed), nil
}

// runStats is what the mutation run measured, for the job log.
type runStats struct {
	n     map[string]int
	total map[string]time.Duration
	tests int
	slow  time.Duration

	confirmed int // survivors rerun against the whole package
}

func newRunStats() *runStats {
	return &runStats{n: map[string]int{}, total: map[string]time.Duration{}}
}

func (s *runStats) add(verdict string, d time.Duration, tests int) {
	s.n[verdict]++
	s.total[verdict] += d
	s.tests += tests
	s.slow = max(s.slow, d)
}

func (s *runStats) report(pkg string) string {
	var all time.Duration
	runs := 0
	var parts []string
	for _, v := range []string{vKilled, vLived, vTimedOut, vNotViable} {
		if s.n[v] == 0 {
			continue
		}
		all += s.total[v]
		runs += s.n[v]
		parts = append(parts, fmt.Sprintf("%s %d (%.1fs each)", v, s.n[v], s.total[v].Seconds()/float64(s.n[v])))
	}
	if runs == 0 {
		return pkg + ": no mutant was run"
	}
	return fmt.Sprintf("%s: %d mutants run in %s, %.1fs each, slowest %s; %s; %.0f tests per mutant on average; %d survivors confirmed against the whole package",
		pkg, runs, all.Round(time.Second), all.Seconds()/float64(runs), s.slow.Round(time.Second), strings.Join(parts, ", "), float64(s.tests)/float64(runs), s.confirmed)
}
