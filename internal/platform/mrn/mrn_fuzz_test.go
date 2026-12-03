package mrn

import (
	"strings"
	"testing"
)

// FuzzMRNParse (TST-019 case 1): Parse never panics, every accepted MRN
// round-trips through String, and a pattern wildcard never reaches across a
// colon boundary into another segment.
func FuzzMRNParse(f *testing.F) {
	for _, s := range []string{
		"mrn:storage:acme:proj:bucket/invoices/object/2026/q3.pdf",
		"mrn:core:::agent/a1",
		"mrn:storage:acme::bucket/x:y:z",
		"mrn:storage:acmecorp:x:y",
		"MRN:storage:acme:p:x",
		"mrn:storage:acme:p:bucket/../secret",
		"mrn:storage:acme:p:bucket//x",
		"mrn:storage:acme:p:/x",
		"mrn:storage:acme:p:x%2f",
		"mrn:storage:ac*e:p:x",
		"mrn:s:t:p:caf\u0065\u0301",
		"mrn:s:t:p",
		"",
	} {
		f.Add(s, "mrn:storage:acme:*:*")
	}
	f.Add("mrn:storage:acme:p:bucket/public/x", "mrn:storage:acme:p:bucket/public/*")
	f.Add("mrn:storage:acmecorp:p:x", "mrn:storage:acme*:p:*")

	f.Fuzz(func(t *testing.T, resource, pattern string) {
		m, err := Parse(resource)
		if err == nil {
			if again, err := Parse(m.String()); err != nil || again != m {
				t.Fatalf("Parse(%q).String() = %q does not round-trip: %v %+v", resource, m.String(), err, again)
			}
			if m.String() != resource {
				t.Fatalf("accepted %q but renders it as %q: two spellings of one resource", resource, m.String())
			}
			if strings.ContainsRune(m.ResourcePath, '*') {
				t.Fatalf("a concrete MRN carries a wildcard: %q", resource)
			}
		}

		ok, merr := MatchPattern(pattern, resource)
		if merr != nil {
			if ok {
				t.Fatalf("MatchPattern returned true with an error")
			}
			return
		}
		if !ok {
			return
		}
		p, _ := ParsePattern(pattern)
		// Each head segment either is "*" or equals the resource's exactly: no
		// prefix, suffix or cross-colon match.
		for _, seg := range [][2]string{{p.Service, m.Service}, {p.Tenant, m.Tenant}, {p.Project, m.Project}} {
			if seg[0] != "*" && seg[0] != seg[1] {
				t.Fatalf("pattern segment %q matched resource segment %q (%q vs %q)", seg[0], seg[1], pattern, resource)
			}
		}
		if p.ResourcePath != "*" && !strings.HasSuffix(p.ResourcePath, "*") && p.ResourcePath != m.ResourcePath {
			t.Fatalf("literal path pattern %q matched %q", p.ResourcePath, m.ResourcePath)
		}
	})
}
