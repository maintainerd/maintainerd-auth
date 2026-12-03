package oauth

import (
	"strings"
	"testing"
	"unicode"

	"github.com/lib/pq"
)

// FuzzScopeParse (TST-019 case 6): every scope splitter on the authorize and
// token paths agrees on the tokens (so a Unicode space cannot split a scope on
// one side and not the other), no token is empty or holds whitespace, and a
// scope set the client allow-list accepts is a subset of that allow-list (or of
// the baseline OIDC scopes when the list is empty).
func FuzzScopeParse(f *testing.F) {
	for _, s := range [][2]string{
		{"openid profile email", ""},
		{"openid  profile\temail\n", "openid,profile"},
		{"openid admin", "openid"},
		{"openid admin", "openid,admin"},
		{"admin", ""},
		{"", "openid"},
		{"  ", ""},
		{"openid OPENID", "openid"},
		{"read:all write:all", "read:all"},
		{"offline_access", " offline_access "},
	} {
		f.Add(s[0], s[1])
	}

	f.Fuzz(func(t *testing.T, scope, allowedCSV string) {
		a, b, c := parseScopes(scope), splitScopes(scope), parseScopeFields(scope)
		if len(a) != len(b) || len(a) != len(c) {
			t.Fatalf("splitters disagree on %q: %q %q %q", scope, a, b, c)
		}
		for i, tok := range a {
			if tok != b[i] || tok != c[i] {
				t.Fatalf("splitters disagree on %q: %q %q %q", scope, a, b, c)
			}
			if tok == "" || strings.IndexFunc(tok, unicode.IsSpace) >= 0 {
				t.Fatalf("token %q of %q is empty or holds whitespace", tok, scope)
			}
		}

		var allowedList pq.StringArray
		if allowedCSV != "" {
			allowedList = strings.Split(allowedCSV, ",")
		}
		if validateClientAllowedScopes(&Client{AllowedScopes: allowedList}, scope) != nil {
			return
		}
		allowed := scopeSet(allowedList)
		if len(allowed) == 0 {
			allowed = baselineScopes
		}
		for _, tok := range a {
			if _, ok := allowed[tok]; !ok {
				t.Fatalf("scope %q accepted outside the allow-list %q", tok, allowedCSV)
			}
		}
	})
}
