package oauth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"log/slog"
	"sync"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"

	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	jwtplatform "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"gorm.io/gorm"
)

// The signing_keys table is the ONE key set every replica shares. Each active
// global row is a key this server trusts: the newest row that can sign is the
// signer, every other active row verifies only. Each process holds a copy of
// that set (jwt.InstallKeySet) and reloads it every SigningKeySyncInterval, at
// once after a local rotate/retire/compromise, and on a token whose kid it does
// not hold. A key whose row stops being active therefore stops signing,
// verifying and being published on every replica within one interval.
//
// JWT_PRIVATE_KEY is required and is the boot key: it is registered as a row
// with no stored private key (the key stays in the environment) so it lives in
// the same set, can be rotated away from, retired and marked compromised like
// any other key.

// SigningKeySyncInterval bounds how long a replica lags a rotation, retirement
// or compromise made on another replica.
const SigningKeySyncInterval = time.Minute

// signingKeyMissRefreshInterval rate-limits the reload an unknown kid triggers:
// any caller can send a token with a random kid.
const signingKeyMissRefreshInterval = 5 * time.Second

// envKeyEncryptionKeyID marks the row of the JWT_PRIVATE_KEY key: its private
// key is not stored, it comes from the environment.
const envKeyEncryptionKeyID = "env"

// InitSigningKeys registers the JWT_PRIVATE_KEY key in signing_keys, loads the
// table's active keys into this process, and reloads them when a token names a
// kid this process does not hold. Call it after migrations and jwt.InitJWTKeys.
func InitSigningKeys(ctx context.Context, db *gorm.DB) error {
	repo := NewSigningKeyRepository(db)
	if err := registerEnvSigningKey(repo); err != nil {
		return err
	}
	if err := syncSigningKeys(ctx, repo); err != nil {
		return err
	}
	jwtplatform.SetKeyRefresher(newMissRefresher(repo))
	return nil
}

// StartSigningKeySync reloads the key set every period until ctx is cancelled.
func StartSigningKeySync(ctx context.Context, db *gorm.DB, period time.Duration) {
	if db == nil {
		slog.ErrorContext(ctx, "signing key sync: no database handle; keys changed on other replicas are not picked up")
		return
	}
	repo := NewSigningKeyRepository(db)
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := syncSigningKeys(ctx, repo); err != nil {
				slog.ErrorContext(ctx, "signing key sync failed", "error", err)
			}
		}
	}
}

func newMissRefresher(repo SigningKeyRepository) func(context.Context) bool {
	var mu sync.Mutex
	var last time.Time
	return func(ctx context.Context) bool {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(last) < signingKeyMissRefreshInterval {
			return false
		}
		last = time.Now()
		return syncSigningKeys(ctx, repo) == nil
	}
}

// registerEnvSigningKey gives the JWT_PRIVATE_KEY key its row (public key only).
func registerEnvSigningKey(repo SigningKeyRepository) error {
	priv, err := jwtplatform.ParseSigningKeyPEM(config.JWTPrivateKey)
	if err != nil {
		return fmt.Errorf("signing key: JWT_PRIVATE_KEY: %w", err)
	}
	kid := jwtplatform.EnvKeyID()
	registered := func() (bool, error) {
		row, err := repo.FindByKID(kid)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("signing key: query DB: %w", err)
		}
		if pub, perr := jwtlib.ParseRSAPublicKeyFromPEM([]byte(row.PublicKeyPEM)); perr != nil || !pub.Equal(&priv.PublicKey) {
			// One kid naming two keys makes every verifier pick the wrong one.
			return false, fmt.Errorf("signing key: JWT_KEY_ID %q already names a different key in signing_keys; give the new JWT_PRIVATE_KEY a new JWT_KEY_ID", kid)
		}
		return true, nil
	}
	if ok, err := registered(); ok || err != nil {
		return err
	}
	pubPEM, err := publicKeyPEM(&priv.PublicKey)
	if err != nil {
		return err
	}
	if err := repo.Create(&SigningKey{
		KID:                 kid,
		Algorithm:           "RS256",
		Use:                 "sig",
		Status:              shared.StatusActive,
		PublicKeyPEM:        pubPEM,
		PrivateKeyEncrypted: []byte{}, // NOT NULL column; empty = not stored
		KeyEncryptionKeyID:  envKeyEncryptionKeyID,
	}); err != nil {
		// Another replica booting at the same moment may have registered it.
		if ok, ferr := registered(); ok {
			return nil
		} else if ferr != nil {
			return ferr
		}
		return fmt.Errorf("signing key: register JWT_PRIVATE_KEY: %w", err)
	}
	return nil
}

// syncSigningKeys makes this process's key set equal the active global rows.
func syncSigningKeys(ctx context.Context, repo SigningKeyRepository) error {
	rows, err := repo.FindActiveByTenantID(0)
	if err != nil {
		return fmt.Errorf("signing key: query DB: %w", err)
	}
	var signer *rsa.PrivateKey
	var signerKID string
	verifyOnly := make([]jwtplatform.PublicKeyEntry, 0, len(rows))
	ring := make([]jwtplatform.PrivateKeyEntry, 0, len(rows))
	for i := range rows { // newest first: the newest row that can sign, signs
		row := &rows[i]
		pub, err := jwtlib.ParseRSAPublicKeyFromPEM([]byte(row.PublicKeyPEM))
		if err != nil {
			slog.WarnContext(ctx, "signing key: unreadable public key, key not trusted", "kid", row.KID, "error", err)
			continue
		}
		priv, err := rowPrivateKey(row)
		if err != nil {
			if signer == nil { // older rows only feed the SAML key ring; don't log them every sync
				slog.WarnContext(ctx, "signing key: private key unusable, key verifies only", "kid", row.KID, "error", err)
			}
			priv = nil
		} else if priv != nil && !priv.PublicKey.Equal(pub) {
			priv = nil
		}
		if priv != nil {
			ring = append(ring, jwtplatform.PrivateKeyEntry{KID: row.KID, Key: priv, CreatedAt: row.CreatedAt})
			if signer == nil {
				signer, signerKID = priv, row.KID
				continue
			}
		}
		verifyOnly = append(verifyOnly, jwtplatform.PublicKeyEntry{KID: row.KID, PubKey: pub})
	}
	// Installed even without a signer: a set whose every key was disowned must
	// stop verifying them, and an outage is better than signing with one.
	jwtplatform.InstallKeySet(signer, signerKID, verifyOnly)
	jwtplatform.InstallPrivateKeyRing(ring)
	if signer == nil {
		return errors.New("signing key: no active signing key can sign; rotate a new key in")
	}
	return nil
}

// rowPrivateKey returns a row's private key, or nil when it is not stored here
// (an earlier JWT_PRIVATE_KEY's row, which can only verify).
func rowPrivateKey(row *SigningKey) (*rsa.PrivateKey, error) {
	switch {
	case len(row.PrivateKeyEncrypted) == 0:
		if row.KID != jwtplatform.EnvKeyID() || len(config.JWTPrivateKey) == 0 {
			return nil, nil
		}
		return jwtplatform.ParseSigningKeyPEM(config.JWTPrivateKey)
	case row.KeyEncryptionKeyID == kekHKDFv2 || row.KeyEncryptionKeyID == kekMasterV1:
		decrypt := crypto.DecryptSigningKey
		if row.KeyEncryptionKeyID == kekMasterV1 { // written before PLT-018
			decrypt = crypto.DecryptBytes
		}
		// Retired keys too, so rotating APP_ENCRYPTION_KEY does not strand the
		// signing keys sealed under the old one.
		var err error
		for _, kek := range append([][]byte{config.AppEncryptionKey}, config.AppEncryptionPreviousKeys...) {
			var privPEM []byte
			if privPEM, err = decrypt(row.PrivateKeyEncrypted, kek); err == nil {
				return jwtplatform.ParseSigningKeyPEM(privPEM)
			}
		}
		return nil, fmt.Errorf("decrypt: %w", err)
	default:
		return jwtplatform.ParseSigningKeyPEM(row.PrivateKeyEncrypted)
	}
}

// RotateGlobalSigningKey mints a fresh global RS256 key, PERSISTS it to
// signing_keys, makes it this process's signer (other replicas follow within
// SigningKeySyncInterval), and retires keys that stopped signing longer ago than
// signingKeyRetentionWindow.
func RotateGlobalSigningKey(ctx context.Context, db *gorm.DB) error {
	return rotateGlobalSigningKey(ctx, NewSigningKeyRepository(db))
}

// signingKeyRetentionWindow is how long a superseded key stays published. It
// matches the refresh-token TTL, which is the longest any token this server
// issued can remain valid.
var signingKeyRetentionWindow = jwtplatform.RefreshTokenTTL

func rotateGlobalSigningKey(ctx context.Context, repo SigningKeyRepository) error {
	previous, err := repo.FindActiveByTenantID(0)
	if err != nil {
		return fmt.Errorf("signing key: query DB: %w", err)
	}

	_, privPEM, pubPEM, err := generateGlobalKeyMaterial()
	if err != nil {
		return err
	}

	storedKey, kekID, err := encryptPrivateKeyForStorage(privPEM)
	if err != nil {
		return err
	}

	kid := jwtplatform.GenerateSecureID()
	if err := repo.Create(&SigningKey{
		KID:                 kid,
		Algorithm:           "RS256",
		Use:                 "sig",
		Status:              shared.StatusActive,
		PublicKeyPEM:        pubPEM,
		PrivateKeyEncrypted: storedKey,
		KeyEncryptionKeyID:  kekID,
	}); err != nil {
		return fmt.Errorf("signing key: store rotated key: %w", err)
	}

	// Retention runs from when a key STOPPED signing, not from its creation, or a
	// key that signed for longer than the window would leave JWKS the moment it
	// is replaced. The newest key signs, so a key stopped signing when the next
	// newer one was created; the newest previous key stops now.
	now := time.Now()
	cutoff := now.Add(-signingKeyRetentionWindow)
	supersededAt := now
	for _, old := range previous { // newest first
		if supersededAt.Before(cutoff) {
			if err := repo.RetireByKID(old.KID); err != nil {
				slog.WarnContext(ctx, "superseded signing key could not be retired; JWKS keeps publishing it",
					"kid", old.KID, "error", err)
			}
		}
		supersededAt = old.CreatedAt
	}

	// Load only AFTER the row is committed. Installing first would leave the
	// process signing with a key no restart and no other replica could load.
	if err := syncSigningKeys(ctx, repo); err != nil {
		return fmt.Errorf("signing key: install rotated key: %w", err)
	}

	slog.InfoContext(ctx, "rotated RS256 signing key", "kid", kid, "superseded", len(previous))
	return nil
}

func generateGlobalKeyMaterial() (*rsa.PrivateKey, []byte, string, error) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, "", fmt.Errorf("signing key: generate RSA key: %w", err)
	}
	privPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	})
	pubPEM, err := publicKeyPEM(&privKey.PublicKey)
	if err != nil {
		return nil, nil, "", err
	}
	return privKey, privPEM, pubPEM, nil
}

func publicKeyPEM(pub *rsa.PublicKey) (string, error) {
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", fmt.Errorf("signing key: marshal public key: %w", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})), nil
}

// KEK ids stored in key_encryption_key_id. v1 sealed the private key under
// APP_ENCRYPTION_KEY itself; v2 uses its HKDF signing-key subkey (PLT-018).
const (
	kekMasterV1 = "aes256gcm-v1"
	kekHKDFv2   = "aes256gcm-hkdf-v2"
)

// encryptPrivateKeyForStorage returns the bytes to persist and the KEK id that
// describes them. Storage falls back to plaintext only when APP_ENCRYPTION_KEY
// is absent (config.Init requires it, so only tests take that branch).
func encryptPrivateKeyForStorage(privPEM []byte) ([]byte, string, error) {
	if kek := config.AppEncryptionKey; len(kek) == 32 {
		encrypted, err := crypto.EncryptSigningKey(privPEM, kek)
		if err != nil {
			return nil, "", fmt.Errorf("signing key: encrypt private key: %w", err)
		}
		return encrypted, kekHKDFv2, nil
	}
	return privPEM, "plaintext", nil
}
