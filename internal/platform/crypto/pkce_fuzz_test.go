package crypto

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

// FuzzPKCEVerifier (TST-019 case 10): a verifier is accepted only when it is
// 43-128 characters of the RFC 7636 §4.1 unreserved set, the method is exactly
// S256, and BASE64URL(SHA256(verifier)) equals the stored challenge.
func FuzzPKCEVerifier(f *testing.F) {
	rfc := "dBjftJeZ4CVP-mJ92K1qWXc_ZlLv3FG_bMndtYTdRw0" // RFC 7636 Appendix B
	f.Add(rfc, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "S256")
	f.Add(rfc, rfc, "plain")
	f.Add(rfc, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "s256")
	f.Add(rfc+"\n", "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "S256")
	f.Add("short", ComputeS256Challenge("short"), "S256")
	f.Add("a~b.c_d-e0123456789012345678901234567890123", "", "S256")

	f.Fuzz(func(t *testing.T, verifier, challenge, method string) {
		if ValidatePKCEChallenge(verifier, challenge, method) != nil {
			return
		}
		if method != "S256" {
			t.Fatalf("accepted method %q", method)
		}
		if n := len(verifier); n < 43 || n > 128 {
			t.Fatalf("accepted verifier of length %d", n)
		}
		if i := strings.IndexFunc(verifier, func(r rune) bool { return !strings.ContainsRune(pkceUnreserved, r) }); i >= 0 {
			t.Fatalf("accepted verifier byte %q", verifier[i])
		}
		sum := sha256.Sum256([]byte(verifier))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			t.Fatalf("accepted a verifier that does not hash to the challenge")
		}
	})
}

// pkceUnreserved is the RFC 7636 §4.1 unreserved character set.
const pkceUnreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
