package dpop

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/url"
	"strings"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

// FuzzDPoPProof (TST-019 case 7). Two shapes of input reach ValidateProof:
// an arbitrary header value (raw != ""), and a proof correctly signed by a real
// key over fuzzed claims. Neither may panic, and an accepted proof must name
// this request's method and URL, be fresh, carry a jti, and not be accepted a
// second time.
func FuzzDPoPProof(f *testing.F) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		f.Fatal(err)
	}
	const reqURL = "https://auth.example.com/oauth/token?x=1"

	f.Add("", "POST", "https://auth.example.com/oauth/token", "dpop+jwt", "j1", int64(0))
	f.Add("", "post", "HTTPS://AUTH.example.com/oauth/token#frag", "DPoP+JWT", "j2", int64(-10))
	f.Add("", "POST", "https://auth.example.com/oauth/Token", "dpop+jwt", "j3", int64(0))
	f.Add("", "GET", "https://auth.example.com/oauth/token", "dpop+jwt", "j4", int64(0))
	f.Add("", "POST", "https://auth.example.com.evil/oauth/token", "dpop+jwt", "j5", int64(0))
	f.Add("", "POST", "https://auth.example.com/oauth/token", "jwt", "j6", int64(0))
	f.Add("", "POST", "https://auth.example.com/oauth/token", "dpop+jwt", "", int64(0))
	f.Add("", "POST", "https://auth.example.com/oauth/token", "dpop+jwt", "j7", int64(-3600))
	f.Add("", "POST", "https://auth.example.com/oauth/token", "dpop+jwt", "j8", int64(120))
	f.Add("eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QifQ.e30.", "", "", "", "", int64(0))
	f.Add("a.b.c", "", "", "", "", int64(0))

	f.Fuzz(func(t *testing.T, raw, htm, htu, typ, jti string, iatOffset int64) {
		proof := raw
		if proof == "" {
			if iatOffset > 1<<32 || iatOffset < -(1<<32) {
				return
			}
			tok := jwtlib.NewWithClaims(jwtlib.SigningMethodES256, jwtlib.MapClaims{
				"jti": jti, "htm": htm, "htu": htu, "iat": time.Now().Unix() + iatOffset,
			})
			tok.Header["typ"] = typ
			tok.Header["jwk"] = ecJWK(t, &key.PublicKey)
			signed, serr := tok.SignedString(key)
			if serr != nil {
				t.Fatal(serr)
			}
			proof = signed
		}

		store := &memoryJTIStore{}
		claims, err := ValidateProof(context.Background(), proof, "POST", reqURL, "", store)
		if err != nil {
			return
		}
		if !strings.EqualFold(claims.HTTPMethod, "POST") {
			t.Fatalf("accepted htm %q for POST", claims.HTTPMethod)
		}
		pu, perr := url.Parse(strings.TrimSpace(claims.HTTPURL))
		if perr != nil || !strings.EqualFold(pu.Scheme, "https") || !strings.EqualFold(pu.Host, "auth.example.com") ||
			(pu.EscapedPath() != "/oauth/token") {
			t.Fatalf("accepted htu %q for %s", claims.HTTPURL, reqURL)
		}
		if strings.TrimSpace(claims.JTI) == "" {
			t.Fatalf("accepted a proof without jti")
		}
		if age := time.Since(claims.IssuedAt); age > proofMaxAge+time.Second || age < -31*time.Second {
			t.Fatalf("accepted a proof aged %s", age)
		}
		if _, err := ValidateProof(context.Background(), proof, "POST", reqURL, "", store); err == nil {
			t.Fatalf("the same proof was accepted twice")
		}
	})
}
