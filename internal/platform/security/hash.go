package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/scrypt"
)

// BcryptCost is the work factor for bcrypt password and client-secret hashes.
// 12 meets the minimum recommended by OWASP (2023). MFA backup codes are hashed
// separately with bcrypt.DefaultCost (10).
const BcryptCost = 12

const (
	kdfArgon2id          = "argon2id"
	passwordHashEnvelope = "$maintainerd$"
	passwordSaltSize     = 16
	passwordKeySize      = 32
)

// HashPassword hashes a password using bcrypt. The caller's ctx is propagated
// into the tracing span.
func HashPassword(ctx context.Context, password []byte) ([]byte, error) {
	ctx, span := otel.Tracer("security").Start(ctx, "security.hash_password")
	defer span.End()

	var hash []byte
	var err error
	holdKDFSlot(ctx, 1, func() { hash, err = bcrypt.GenerateFromPassword(bcryptInput(password), BcryptCost) })
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "hash password failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return hash, nil
}

// HashPasswordWithPolicy hashes a password using the tenant-configured storage
// algorithm. Bcrypt remains the legacy/default-compatible format; newer KDFs
// use a self-describing envelope so ComparePassword can verify all formats.
func HashPasswordWithPolicy(ctx context.Context, password []byte, policy PasswordPolicy) ([]byte, error) {
	algorithm := strings.ToLower(strings.TrimSpace(policy.HashAlgorithm))
	if algorithm == "" || algorithm == "bcrypt" {
		return HashPassword(ctx, password)
	}

	ctx, span := otel.Tracer("security").Start(ctx, "security.hash_password_with_policy")
	defer span.End()

	hash, err := hashPasswordKDF(ctx, password, algorithm)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "hash password failed")
		return nil, err
	}
	span.SetStatus(codes.Ok, "")
	return []byte(hash), nil
}

// HashClientSecret hashes a client secret with bcrypt. Client secrets are
// high-entropy random strings, but bcrypt ensures the hash is useless even if
// the database is compromised.
func HashClientSecret(ctx context.Context, secret string) (string, error) {
	ctx, span := otel.Tracer("security").Start(ctx, "security.hash_client_secret")
	defer span.End()

	var hash []byte
	var err error
	holdKDFSlot(ctx, 1, func() { hash, err = bcrypt.GenerateFromPassword(bcryptInput([]byte(secret)), BcryptCost) })
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "hash client secret failed")
		return "", err
	}
	span.SetStatus(codes.Ok, "")
	return string(hash), nil
}

// passwordHashFormat classifies a stored hash by inspecting a cheap prefix so
// the comparison can select exactly one algorithm family. Branching on the
// stored format (rather than try-KDF-then-try-bcrypt with early returns) avoids
// disclosing which algorithm is stored through response timing.
type passwordHashFormat int

const (
	hashFormatBcrypt passwordHashFormat = iota // bcrypt ("$2...") and unknown formats
	hashFormatKDF                              // maintainerd KDF envelope ("$maintainerd$...")
)

func detectPasswordHashFormat(stored string) passwordHashFormat {
	if strings.HasPrefix(stored, passwordHashEnvelope) {
		return hashFormatKDF
	}
	// bcrypt hashes start with "$2"; any other/legacy value is verified on the
	// bcrypt path, which fails closed for malformed input.
	return hashFormatBcrypt
}

// ComparePassword validates passwords hashed by HashPassword. The stored hash format is detected once and a single algorithm family is run,
// so the comparison does not leak the stored algorithm via timing.
func ComparePassword(hash []byte, password []byte) bool {
	ok, _ := comparePassword(waitForKDFSlot, hash, password) // waits for a slot, so never busy
	return ok
}

// ComparePasswordContext is ComparePassword for a sign-in: when the server's
// hashing slots stay taken for PasswordHashMaxWait it gives up with
// ErrPasswordHashingBusy instead of queueing without bound. The caller must
// treat that as unavailable, never as a wrong password. The unknown-user dummy
// comparison goes through the same slots, so shedding says nothing about
// whether an account exists.
func ComparePasswordContext(ctx context.Context, hash []byte, password []byte) (bool, error) {
	return comparePassword(shedAfterKDFWait(ctx), hash, password)
}

func comparePassword(slot kdfSlot, hash []byte, password []byte) (bool, error) {
	switch detectPasswordHashFormat(string(hash)) {
	case hashFormatKDF:
		return verifyPasswordKDF(slot, string(hash), password)
	default:
		var ok bool
		err := slot(1, func() { ok = compareBcrypt(hash, password) })
		return ok, err
	}
}

// CompareClientSecret performs a constant-time bcrypt comparison between a
// plaintext client secret and its stored hash, preventing timing attacks. The
// stored hash format is detected once so only a single algorithm family runs.
// A secret that verified against this exact stored hash recently is accepted
// from the verified-secret cache instead (OAU-039); anything else, including
// every wrong secret, still runs the slow hash.
func CompareClientSecret(plaintext, hash string) bool {
	if verifiedSecrets.verified(hash, plaintext) {
		return true
	}
	ok, _ := comparePassword(waitForKDFSlot, []byte(hash), []byte(plaintext))
	if ok {
		verifiedSecrets.remember(hash, plaintext)
	}
	return ok
}

// IsBcryptHash reports whether a stored hash is a bcrypt hash: the one format
// the MFA backup-code verifiers in mfa and user understand (ARC-005).
func IsBcryptHash(hash string) bool {
	_, err := bcrypt.Cost([]byte(hash))
	return err == nil
}

// compareBcrypt verifies a secret against a bcrypt hash of its sha256 prehash,
// the only form HashPassword/HashClientSecret write. It runs exactly one bcrypt:
// a raw-input fallback made a wrong password for an existing user cost two,
// against one on the unknown-user dummy path, which revealed which accounts
// exist (PLT-004).
func compareBcrypt(hash, secret []byte) bool {
	return bcrypt.CompareHashAndPassword(hash, bcryptInput(secret)) == nil
}

func bcryptInput(input []byte) []byte {
	sum := sha256.Sum256(input)
	return sum[:]
}

func hashPasswordKDF(ctx context.Context, password []byte, algorithm string) (string, error) {
	salt := make([]byte, passwordSaltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	input := bcryptInput(password)

	var params string
	var key []byte
	var kdfErr error
	holdKDFSlot(ctx, kdfThreadsFor(algorithm, nil), func() { params, key, kdfErr = deriveNewPasswordKey(input, salt, algorithm) })
	if kdfErr != nil {
		return "", kdfErr
	}

	enc := base64.RawStdEncoding
	return passwordHashEnvelope + algorithm + "$" + params + "$" + enc.EncodeToString(salt) + "$" + enc.EncodeToString(key), nil
}

// deriveNewPasswordKey runs the KDF for a new hash at this build's parameters.
func deriveNewPasswordKey(input, salt []byte, algorithm string) (params string, key []byte, err error) {
	switch algorithm {
	case kdfArgon2id:
		const timeCost uint32 = 3
		const memoryKiB uint32 = 64 * 1024
		const threads uint8 = 4
		params = fmt.Sprintf("m=%d,t=%d,p=%d", memoryKiB, timeCost, threads)
		key = argon2.IDKey(input, salt, timeCost, memoryKiB, threads, passwordKeySize)
	case "scrypt":
		const n = 32768
		const r = 8
		const p = 1
		params = fmt.Sprintf("n=%d,r=%d,p=%d", n, r, p)
		key, err = scrypt.Key(input, salt, n, r, p, passwordKeySize)
		if err != nil {
			return "", nil, err
		}
	case "pbkdf2":
		const iterations = 600000
		params = fmt.Sprintf("i=%d", iterations)
		key = pbkdf2.Key(input, salt, iterations, passwordKeySize, sha256.New)
	default:
		return "", nil, fmt.Errorf("unsupported password hash algorithm %q", algorithm)
	}
	return params, key, nil
}

// kdfThreadsFor is how many CPU threads one hash of algorithm runs on: the
// argon2id lanes (p), one for the others. params nil means this build's
// defaults (argon2id p=4).
func kdfThreadsFor(algorithm string, params map[string]int) int {
	if algorithm == kdfArgon2id {
		return paramOrDefault(params, "p", 4)
	}
	return 1
}

// storedKDFHash is a parsed "$maintainerd$<algorithm>$<params>$<salt>$<key>" hash.
type storedKDFHash struct {
	algorithm      string
	params         map[string]int
	salt, expected []byte
}

// parseKDFHash parses a stored KDF hash; ok false is a malformed one, which
// matches no password.
func parseKDFHash(stored string) (h storedKDFHash, ok bool) {
	if !strings.HasPrefix(stored, passwordHashEnvelope) {
		return h, false
	}
	parts := strings.Split(stored, "$")
	if len(parts) != 6 || parts[1] != "maintainerd" {
		return h, false
	}
	enc := base64.RawStdEncoding
	salt, saltErr := enc.DecodeString(parts[4])
	expected, keyErr := enc.DecodeString(parts[5])
	if saltErr != nil || keyErr != nil {
		return h, false
	}
	return storedKDFHash{algorithm: parts[2], params: parseHashParams(parts[3]), salt: salt, expected: expected}, true
}

func verifyPasswordKDF(slot kdfSlot, stored string, password []byte) (bool, error) {
	h, ok := parseKDFHash(stored)
	if !ok {
		return false, nil
	}
	input := bcryptInput(password)
	var actual []byte
	var kdfErr error
	if err := slot(kdfThreadsFor(h.algorithm, h.params), func() {
		actual, kdfErr = derivePasswordKDF(input, h.salt, h.algorithm, h.params, len(h.expected))
	}); err != nil {
		return false, err
	}
	// An unsupported algorithm derives nothing and matches nothing.
	return kdfErr == nil && subtle.ConstantTimeCompare(actual, h.expected) == 1, nil
}

func derivePasswordKDF(input, salt []byte, algorithm string, params map[string]int, keyLen int) ([]byte, error) {
	switch algorithm {
	case kdfArgon2id:
		memory := uint32(paramOrDefault(params, "m", 64*1024))                           // #nosec G115 -- KDF parameters parsed from our own stored hash (positive, small); key length is a hash length
		timeCost := uint32(paramOrDefault(params, "t", 3))                               // #nosec G115 -- KDF parameters parsed from our own stored hash (positive, small); key length is a hash length
		threads := uint8(paramOrDefault(params, "p", 4))                                 // #nosec G115 -- KDF parameters parsed from our own stored hash (positive, small); key length is a hash length
		return argon2.IDKey(input, salt, timeCost, memory, threads, uint32(keyLen)), nil // #nosec G115 -- KDF parameters parsed from our own stored hash (positive, small); key length is a hash length
	case "scrypt":
		return scrypt.Key(input, salt, paramOrDefault(params, "n", 32768), paramOrDefault(params, "r", 8), paramOrDefault(params, "p", 1), keyLen)
	case "pbkdf2":
		return pbkdf2.Key(input, salt, paramOrDefault(params, "i", 600000), keyLen, sha256.New), nil
	default:
		return nil, fmt.Errorf("unsupported password hash algorithm %q", algorithm)
	}
}

func parseHashParams(raw string) map[string]int {
	out := map[string]int{}
	for _, part := range strings.Split(raw, ",") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(value)
		if err == nil && n > 0 {
			out[key] = n
		}
	}
	return out
}

func paramOrDefault(params map[string]int, key string, fallback int) int {
	if v, ok := params[key]; ok && v > 0 {
		return v
	}
	return fallback
}
