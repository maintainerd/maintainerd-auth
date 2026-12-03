package iam

import (
	"math/rand"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// TST-018 cases 1-6: the evaluator's algebraic guarantees, checked over random
// documents drawn from a small alphabet so actions and resources collide often.
// A fixed seed keeps failures reproducible; no property-testing dependency.

const propertyRuns = 10000

var (
	propActions   = []string{"a:x", "a:y", "b:x", "a:*", "*:x", "*", "a*", "A:x", "a:x:z"}
	propResources = []string{
		"r:1", "r:2", "s:1", "r:*", "*", "r*",
		"mrn:svc:t1::obj/1", "mrn:svc:t2::obj/1", "mrn:svc:*::obj/*", "mrn:svc:t1::*", "mrn:other:t1::obj/1",
	}
	propEffects = []string{"allow", "deny", "Allow", "DENY"}
)

// concreteResources are the request-side values (no pattern-only shapes).
var concreteResources = []string{"r:1", "r:2", "s:1", "mrn:svc:t1::obj/1", "mrn:svc:t2::obj/1", "mrn:other:t1::obj/1"}

func pick(r *rand.Rand, xs []string) string { return xs[r.Intn(len(xs))] }

func randStatement(r *rand.Rand) PolicyStatement {
	return PolicyStatement{
		Effect:   pick(r, propEffects),
		Action:   []string{pick(r, propActions)},
		Resource: []string{pick(r, propResources)},
	}
}

func randDocs(r *rand.Rand) []PolicyDocument {
	docs := make([]PolicyDocument, 1+r.Intn(3))
	for i := range docs {
		docs[i].Version = policyVersionV1
		for n := r.Intn(4); n > 0; n-- {
			docs[i].Statement = append(docs[i].Statement, randStatement(r))
		}
	}
	return docs
}

func randRequest(r *rand.Rand) AuthzRequest {
	return AuthzRequest{Action: pick(r, []string{"a:x", "a:y", "b:x", "a:x:z", "A:x"}), Resource: pick(r, concreteResources)}
}

func cloneDocs(docs []PolicyDocument) []PolicyDocument {
	out := make([]PolicyDocument, len(docs))
	for i, d := range docs {
		out[i] = PolicyDocument{Version: d.Version, Statement: append([]PolicyStatement(nil), d.Statement...)}
	}
	return out
}

func TestEvaluateProperty_DenyDominates(t *testing.T) {
	r := rand.New(rand.NewSource(18_1))
	for i := 0; i < propertyRuns; i++ {
		docs, q := randDocs(r), randRequest(r)
		deny := PolicyStatement{Effect: pick(r, []string{"deny", "Deny", "DENY"}), Action: []string{q.Action}, Resource: []string{q.Resource}}
		d := &docs[r.Intn(len(docs))]
		at := r.Intn(len(d.Statement) + 1)
		d.Statement = append(d.Statement[:at], append([]PolicyStatement{deny}, d.Statement[at:]...)...)
		if got := Evaluate(docs, q); got.Allowed {
			t.Fatalf("run %d: a matching deny did not win: %+v %+v", i, docs, q)
		}
	}
}

func TestEvaluateProperty_OrderIndependent(t *testing.T) {
	r := rand.New(rand.NewSource(18_2))
	for i := 0; i < propertyRuns; i++ {
		docs, q := randDocs(r), randRequest(r)
		want := Evaluate(docs, q).Allowed

		shuffled := cloneDocs(docs)
		r.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		for k := range shuffled {
			s := shuffled[k].Statement
			r.Shuffle(len(s), func(a, b int) { s[a], s[b] = s[b], s[a] })
		}
		if got := Evaluate(shuffled, q).Allowed; got != want {
			t.Fatalf("run %d: reordering changed the decision %v -> %v: %+v / %+v for %+v", i, want, got, docs, shuffled, q)
		}
	}
}

func TestEvaluateProperty_AllowMonotonicity(t *testing.T) {
	r := rand.New(rand.NewSource(18_3))
	for i := 0; i < propertyRuns; i++ {
		docs, q := randDocs(r), randRequest(r)
		before := Evaluate(docs, q)

		// Removing any allow never turns a deny into an allow.
		removed := cloneDocs(docs)
		for k := range removed {
			kept := removed[k].Statement[:0]
			for _, s := range removed[k].Statement {
				if !strings.EqualFold(s.Effect, "allow") || r.Intn(2) == 0 {
					kept = append(kept, s)
				}
			}
			removed[k].Statement = kept
		}
		if !before.Allowed && Evaluate(removed, q).Allowed {
			t.Fatalf("run %d: removing allows granted access: %+v -> %+v for %+v", i, docs, removed, q)
		}

		// Adding a well-formed statement whose action cannot match never
		// changes the decision.
		added := cloneDocs(docs)
		extra := randStatement(r)
		extra.Action = []string{"zz:never"}
		idx := r.Intn(len(added))
		added[idx].Statement = append(added[idx].Statement, extra)
		if after := Evaluate(added, q); !reflect.DeepEqual(after, before) {
			t.Fatalf("run %d: a non-matching statement changed %+v -> %+v", i, before, after)
		}
	}
}

// TST-018 case 5: effects are case-insensitive; action matching is
// case-SENSITIVE by design (actions are canonical lowercase identifiers).
func TestEvaluate_EffectCaseInsensitiveActionCaseSensitive(t *testing.T) {
	q := AuthzRequest{Action: "svc:read", Resource: "r:1"}
	for _, eff := range []string{"DENY", "Deny", "deny"} {
		docs := []PolicyDocument{{Version: policyVersionV1, Statement: []PolicyStatement{
			{Effect: "allow", Action: []string{"*"}, Resource: []string{"*"}},
			{Effect: eff, Action: []string{"svc:read"}, Resource: []string{"r:1"}},
		}}}
		if d := Evaluate(docs, q); d.Allowed || d.Reason != decisionExplicitDeny {
			t.Errorf("effect %q: got %+v, want explicit deny", eff, d)
		}
	}
	allowUpper := []PolicyDocument{{Version: policyVersionV1, Statement: []PolicyStatement{
		{Effect: "ALLOW", Action: []string{"SVC:READ"}, Resource: []string{"*"}},
	}}}
	if d := Evaluate(allowUpper, q); d.Allowed {
		t.Errorf("action match must be case-sensitive: %+v", d)
	}
	allowUpper[0].Statement[0].Action = []string{"svc:read"}
	if d := Evaluate(allowUpper, q); !d.Allowed {
		t.Errorf("ALLOW effect must be honoured case-insensitively: %+v", d)
	}
}

// globOracle is the reference semantics for wildcardMatch: after trimming, an
// empty side never matches, and "*" stands for any run of bytes.
func globOracle(pattern, value string) bool {
	pattern, value = strings.TrimSpace(pattern), strings.TrimSpace(value)
	if pattern == "" || value == "" {
		return false
	}
	parts := strings.Split(pattern, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile(`(?s)\A` + strings.Join(parts, ".*") + `\z`).MatchString(value)
}

// TST-018 case 4: wildcardMatch agrees with the regexp oracle.
func TestWildcardMatchProperty_AgreesWithRegexpOracle(t *testing.T) {
	r := rand.New(rand.NewSource(18_4))
	alpha := []byte("ab:*")
	gen := func(max int) string {
		b := make([]byte, r.Intn(max+1))
		for i := range b {
			b[i] = alpha[r.Intn(len(alpha))]
		}
		return string(b)
	}
	for i := 0; i < propertyRuns; i++ {
		p, v := gen(6), strings.ReplaceAll(gen(8), "*", "b")
		if got, want := wildcardMatch(p, v), globOracle(p, v); got != want {
			t.Fatalf("wildcardMatch(%q, %q) = %v, oracle %v", p, v, got, want)
		}
	}
}

// FuzzWildcardMatch (TST-018 case 6, TST-019 case 11): no panic; agrees with
// the oracle for every input.
func FuzzWildcardMatch(f *testing.F) {
	for _, s := range [][2]string{
		{"svc:*", "svc:read"}, {"*:read", "svc:read"}, {"svc:*:read", "svc:read"}, {"a*a", "a"},
		{"*ab*ba", "aba"}, {"a*ba", "aba"}, {"**", "x"}, {" svc:* ", "svc:x "}, {"*", ""}, {"", ""},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, pattern, value string) {
		if !utf8.ValidString(pattern) || !utf8.ValidString(value) {
			return // the oracle's regexp cannot compile invalid UTF-8
		}
		if got, want := wildcardMatch(pattern, value), globOracle(pattern, value); got != want {
			t.Fatalf("wildcardMatch(%q, %q) = %v, oracle %v", pattern, value, got, want)
		}
	})
}
