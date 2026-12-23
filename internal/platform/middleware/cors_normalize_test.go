package middleware

import "testing"

// The nightly fuzz found "http:// ": the host parsed, so the origin
// normalised to itself, but TrimSpace emptied it on a second pass.
func TestNormalizeOrigin_RefusesWhitespaceHost(t *testing.T) {
	for _, raw := range []string{"http:// ", "https:// :443", "https://a b.example.com"} {
		if got := NormalizeOrigin(raw); got != "" {
			t.Errorf("NormalizeOrigin(%q) = %q, want \"\"", raw, got)
		}
	}
	if got := NormalizeOrigin("https://App.Example.com:443"); got != "https://app.example.com" {
		t.Errorf("a plain origin changed: %q", got)
	}
}
