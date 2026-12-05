package crypto

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"regexp"
)

// PKCE constants following RFC 7636.
const (
	// PKCEMinVerifierLength is the minimum allowed code_verifier length (43 chars).
	PKCEMinVerifierLength = 43
	// PKCEMaxVerifierLength is the maximum allowed code_verifier length (128 chars).
	PKCEMaxVerifierLength = 128
	// PKCEChallengeMethodS256 is the only supported challenge method.
	PKCEChallengeMethodS256 = "S256"
)

// pkceVerifierPattern matches the allowed characters per RFC 7636 §4.1:
// [A-Z] / [a-z] / [0-9] / "-" / "." / "_" / "~"
var pkceVerifierPattern = regexp.MustCompile(`^[A-Za-z0-9\-._~]+$`)

// ValidatePKCEChallenge verifies that the code_challenge_method is S256 and
// that the code_verifier produces the expected code_challenge. Returns an error
// describing the failure if validation fails.
func ValidatePKCEChallenge(codeVerifier, codeChallenge, codeChallengeMethod string) error {
	if codeChallengeMethod != PKCEChallengeMethodS256 {
		return fmt.Errorf("unsupported code_challenge_method: %s", codeChallengeMethod)
	}

	if len(codeVerifier) < PKCEMinVerifierLength || len(codeVerifier) > PKCEMaxVerifierLength {
		return fmt.Errorf("code_verifier length must be between %d and %d", PKCEMinVerifierLength, PKCEMaxVerifierLength)
	}

	if !pkceVerifierPattern.MatchString(codeVerifier) {
		return fmt.Errorf("code_verifier contains invalid characters")
	}

	computed := ComputeS256Challenge(codeVerifier)
	if computed != codeChallenge {
		return fmt.Errorf("code_verifier does not match code_challenge")
	}

	return nil
}

// ComputeS256Challenge computes the S256 code challenge for a given verifier:
// BASE64URL(SHA256(code_verifier)) per RFC 7636 §4.2.
func ComputeS256Challenge(codeVerifier string) string {
	sum := sha256.Sum256([]byte(codeVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// HashAuthorizationCode produces a SHA-256 hash of the raw authorization code
// for storage. The raw code is never persisted.
func HashAuthorizationCode(code string) string {
	// Not a password hash: every input is a 256-bit server-generated random token, so a fast hash is the right lookup key.
	sum := sha256.Sum256([]byte(code))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// HashRefreshToken produces a SHA-256 hash of the raw refresh token for
// storage. The raw token is never persisted.
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// HashOAuthBindingToken produces a SHA-256 hash of a browser-binding secret for
// storage on a pending authorize request. The raw secret lives only in the
// initiating browser's httpOnly cookie and is never persisted, so a leaked
// request_id alone cannot be continued from another session.
func HashOAuthBindingToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// GeneratePKCEChallenge derives the S256 code_challenge for a verifier
// (RFC 7636 §4.2): BASE64URL(SHA256(ASCII(verifier))), unpadded.
//
// The counterpart to ValidatePKCEChallenge, for the flows where WE are the
// client — the provider leg of brokered sign-in and account linking.
func GeneratePKCEChallenge(codeVerifier string) string {
	sum := sha256.Sum256([]byte(codeVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
