package main

import (
	"strings"
	"testing"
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
