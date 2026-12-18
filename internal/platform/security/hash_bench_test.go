package security

import (
	"context"
	"testing"
)

// BenchmarkCompareClientSecret is one client_secret_basic check of a correct
// secret, as every token, introspection and revocation request makes (OAU-039).
func BenchmarkCompareClientSecret(b *testing.B) {
	const secret = "a-256-bit-random-client-secret-of-the-usual-length-0123456789ab"
	hash, err := HashClientSecret(context.Background(), secret)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if !CompareClientSecret(secret, hash) {
			b.Fatal("secret did not verify")
		}
	}
}
