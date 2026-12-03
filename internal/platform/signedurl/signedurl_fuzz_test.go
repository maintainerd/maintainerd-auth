package signedurl

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

// FuzzSignedURL (TST-019 case 9): a link signed for fuzzed parameters
// validates as issued, and any single-byte change to its query that changes
// what the query MEANS (its decoded values) is refused. A change that decodes
// to the same values (for example "%2f" to "%2F") may validate: the MAC covers
// the parameters, not their spelling.
func FuzzSignedURL(f *testing.F) {
	signer, err := NewSigner([]byte(testHMACSecret))
	if err != nil {
		f.Fatal(err)
	}
	f.Add("token", "abc123", "email", "user@example.com", uint16(3), byte('x'))
	f.Add("invite_token", "a&b=c", "x", "", uint16(0), byte('&'))
	f.Add("t", "100%", "u", "a+b c", uint16(40), byte('%'))
	f.Add("expires", "9999999999", "sig", "forged", uint16(10), byte('9'))
	f.Add("k", "v/w", "k2", "é", uint16(65535), byte('F'))

	f.Fuzz(func(t *testing.T, k1, v1, k2, v2 string, pos uint16, b byte) {
		params := map[string]string{k1: v1, k2: v2}
		signed, err := signer.GenerateSignedURL(PurposeResetPassword, "https://app.example.com/reset", params, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		rawQuery := signed[strings.IndexByte(signed, '?')+1:]
		values, err := url.ParseQuery(rawQuery)
		if err != nil {
			t.Fatalf("generated an unparseable query %q: %v", rawQuery, err)
		}
		got, err := signer.ValidateSignedURL(PurposeResetPassword, values)
		if err != nil {
			t.Fatalf("a freshly signed link was refused: %v", err)
		}
		for k, v := range params {
			if k != "expires" && k != "sig" && got[k] != v {
				t.Fatalf("param %q: got %q want %q", k, got[k], v)
			}
		}
		if _, err := signer.ValidateSignedURL(PurposeMagicLink, values); err == nil {
			t.Fatalf("a reset link validated for another purpose")
		}

		i := int(pos) % len(rawQuery)
		if rawQuery[i] == b {
			return
		}
		mutated := rawQuery[:i] + string([]byte{b}) + rawQuery[i+1:]
		mv, perr := url.ParseQuery(mutated)
		if perr != nil || reflect.DeepEqual(mv, values) {
			return
		}
		if _, err := signer.ValidateSignedURL(PurposeResetPassword, mv); err == nil {
			t.Fatalf("mutated query validated: %q -> %q", rawQuery, mutated)
		}
	})
}
