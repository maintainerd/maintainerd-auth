package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
)

const GCMNonceSize = 12

var EncryptBytes = encryptBytes

func encryptBytes(plaintext, key []byte) ([]byte, error) {
	return sealGCM(plaintext, key, nil)
}

// sealGCM is AES-256-GCM with a random nonce prepended; aad is authenticated
// but not stored, so the same aad must be supplied to openGCM.
func sealGCM(plaintext, key, aad []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes (AES-256)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	nonce := make([]byte, GCMNonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	result := gcm.Seal(nonce, nonce, plaintext, aad) // #nosec G407 -- random nonce prepended to ciphertext
	return result, nil
}

var DecryptBytes = decryptBytes

func decryptBytes(ciphertext, key []byte) ([]byte, error) {
	return openGCM(ciphertext, key, nil)
}

func openGCM(ciphertext, key, aad []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes (AES-256)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	if len(ciphertext) < GCMNonceSize {
		return nil, fmt.Errorf("ciphertext too short (%d bytes)", len(ciphertext))
	}
	nonce, ciphertextOnly := ciphertext[:GCMNonceSize], ciphertext[GCMNonceSize:]
	result, err := gcm.Open(nil, nonce, ciphertextOnly, aad)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return result, nil
}

func EncryptString(plaintext string, key []byte) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	ct, err := EncryptBytes([]byte(plaintext), key)
	if err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(ct), nil
}

func DecryptString(ciphertext string, key []byte) (string, error) {
	if ciphertext == "" {
		return "", nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("decrypt: invalid base64: %w", err)
	}
	pt, err := DecryptBytes(raw, key)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func appEncryptionKey() []byte {
	return config.AppEncryptionKey()
}

// At-rest envelopes. Each tags a ciphertext with the id of the master key that
// produced it, so a retired key (APP_ENCRYPTION_KEYS_PREVIOUS) can still decrypt
// its own rows while new writes use the current key.
//
//   - "k2:<key-id>:<b64>" (current, PLT-018): AES-256-GCM under an HKDF-SHA256
//     subkey of the master key, with the storage context (AtRestContext: table,
//     column and owning tenant or user) as AAD. A ciphertext copied to another
//     tenant's row, or to another column, fails to decrypt.
//   - "k1:<key-id>:<b64>" (legacy): the master key directly, no AAD. Still read so
//     existing rows keep working; rewritten as k2 on the next save of the secret.
//   - untagged base64 (legacy, pre-tag): tried against every configured key.
const (
	atRestKeyPrefix   = "k1:"
	atRestKeyPrefixV2 = "k2:"
)

// HKDF info strings. Distinct infos give independent subkeys, so the key that
// seals column secrets never touches signing-key storage and vice versa.
const (
	hkdfInfoAtRest     = "maintainerd/at-rest/v2/secret"
	hkdfInfoSigningKey = "maintainerd/at-rest/v2/signing-key"
)

func deriveSubkey(master []byte, info string) ([]byte, error) {
	return hkdf.Key(sha256.New, master, nil, info, 32)
}

// Storage purposes, shared by each column's writer and reader. A client secret
// moves between secret_encrypted and previous_secret_encrypted on rotation, so
// both columns share one purpose.
const (
	PurposeClientSecret    = "clients.secret"
	PurposeIdPClientSecret = "identity_providers.provider_client_secret_encrypted"
	PurposeWebhookSecret   = "webhook_endpoints.secret_encrypted"
	PurposeEmailPassword   = "email_config.password_encrypted" // #nosec G101 -- an at-rest AAD purpose label, not a credential
	PurposeSMSAuthToken    = "sms_config.auth_token_encrypted" // #nosec G101 -- an at-rest AAD purpose label, not a credential
	PurposeTOTPSecret      = "user_mfa_totp_secrets.secret"    // #nosec G101 -- an at-rest AAD purpose label, not a credential
)

// AtRestContext is the AAD for a stored secret: purpose names the table and
// column (a Purpose* constant), owner the row's tenant (or, for TOTP, user) id.
func AtRestContext(purpose string, owner int64) string {
	return purpose + ":" + strconv.FormatInt(owner, 10)
}

// atRestKeyID is a short, stable fingerprint of a key. It is derived rather than
// configured so no deployment has to name its keys, and it is truncated so the
// stored tag reveals nothing usable about the key itself.
func atRestKeyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:4])
}

// atRestDecryptionKeys is the current key followed by the retired decrypt-only keys.
func atRestDecryptionKeys() [][]byte {
	keys := make([][]byte, 0, 1+len(config.AppEncryptionPreviousKeys()))
	if len(config.AppEncryptionKey()) > 0 {
		keys = append(keys, config.AppEncryptionKey())
	}
	keys = append(keys, config.AppEncryptionPreviousKeys()...)
	return keys
}

// AtRestPrefix is what every value starts with that EncryptAtRest seals now. A
// stored value that starts with anything else is under a retired key or in an
// older envelope.
func AtRestPrefix() (string, error) {
	key := appEncryptionKey()
	if len(key) != 32 {
		return "", fmt.Errorf("encryption key must be 32 bytes (AES-256)")
	}
	return atRestKeyPrefixV2 + atRestKeyID(key) + ":", nil
}

// EncryptAtRest seals plaintext for storage under aad (see AtRestContext).
var EncryptAtRest = func(plaintext, aad string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	if aad == "" {
		return "", fmt.Errorf("encrypt: at-rest context is required")
	}
	prefix, err := AtRestPrefix()
	if err != nil {
		return "", err
	}
	subkey, err := deriveSubkey(appEncryptionKey(), hkdfInfoAtRest)
	if err != nil {
		return "", err
	}
	ct, err := sealGCM([]byte(plaintext), subkey, []byte(aad))
	if err != nil {
		return "", err
	}
	return prefix + base64.RawStdEncoding.EncodeToString(ct), nil
}

// DecryptAtRest opens a stored value. aad must be the context it was sealed
// under; legacy k1 and untagged values carry no AAD and ignore it.
var DecryptAtRest = func(ciphertext, aad string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}

	if version, keyID, encoded, ok := splitAtRestValue(ciphertext); ok {
		for _, key := range atRestDecryptionKeys() {
			if atRestKeyID(key) != keyID {
				continue
			}
			if version == atRestKeyPrefix {
				return DecryptString(encoded, key)
			}
			raw, err := base64.RawStdEncoding.DecodeString(encoded)
			if err != nil {
				return "", fmt.Errorf("decrypt: invalid base64: %w", err)
			}
			subkey, err := deriveSubkey(key, hkdfInfoAtRest)
			if err != nil {
				return "", err
			}
			pt, err := openGCM(raw, subkey, []byte(aad))
			if err != nil {
				return "", err
			}
			return string(pt), nil
		}
		// Naming the missing key id is what makes a botched rotation diagnosable;
		// the id is a truncated hash, so it is safe to surface.
		return "", fmt.Errorf("decrypt: no configured key matches key id %q", keyID)
	}

	// Legacy untagged value: try every key, current first.
	var lastErr error
	for _, key := range atRestDecryptionKeys() {
		plaintext, err := DecryptString(ciphertext, key)
		if err == nil {
			return plaintext, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no encryption key configured")
	}
	return "", fmt.Errorf("decrypt: no configured key could decrypt this value: %w", lastErr)
}

// EncryptSigningKey seals a DB-stored signing private key under the
// signing-key subkey of master.
func EncryptSigningKey(plaintext, master []byte) ([]byte, error) {
	subkey, err := deriveSubkey(master, hkdfInfoSigningKey)
	if err != nil {
		return nil, err
	}
	return EncryptBytes(plaintext, subkey)
}

// DecryptSigningKey opens a private key sealed by EncryptSigningKey. Rows
// sealed under the master key itself (KEK id "aes256gcm-v1") use DecryptBytes.
func DecryptSigningKey(ciphertext, master []byte) ([]byte, error) {
	subkey, err := deriveSubkey(master, hkdfInfoSigningKey)
	if err != nil {
		return nil, err
	}
	return DecryptBytes(ciphertext, subkey)
}

// splitAtRestValue parses the "k1:" / "k2:" "<key-id>:<ciphertext>" envelope.
func splitAtRestValue(value string) (version, keyID, encoded string, ok bool) {
	switch {
	case strings.HasPrefix(value, atRestKeyPrefixV2):
		version = atRestKeyPrefixV2
	case strings.HasPrefix(value, atRestKeyPrefix):
		version = atRestKeyPrefix
	default:
		return "", "", "", false
	}
	rest := value[len(version):]
	idx := strings.Index(rest, ":")
	if idx <= 0 {
		return "", "", "", false
	}
	return version, rest[:idx], rest[idx+1:], true
}

// IsEncryptedAtRest reports whether a stored value carries a key tag (k1 or k2).
func IsEncryptedAtRest(value string) bool {
	_, _, _, ok := splitAtRestValue(value)
	return ok
}

// SafeDecryptAtRest decrypts a stored value, returning "" (and logging) when it
// cannot be decrypted. It never returns undecryptable input as plaintext: the
// project has no pre-encryption rows, so that fallback only let a database
// writer plant a chosen secret (a TOTP seed, an IdP client secret, a webhook
// signing key) in place of a ciphertext (PLT-018). Callers treat "" as "no
// usable secret" and fail closed.
func SafeDecryptAtRest(value, aad string) string {
	if value == "" {
		return ""
	}
	dec, err := DecryptAtRest(value, aad)
	if err == nil {
		return dec
	}
	slog.Error("failed to decrypt a value encrypted at rest; "+
		"check APP_ENCRYPTION_KEY and APP_ENCRYPTION_KEYS_PREVIOUS",
		"tagged", IsEncryptedAtRest(value), "error", err)
	return ""
}
