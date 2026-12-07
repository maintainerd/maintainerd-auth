package oauth

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"

	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	jwtplatform "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/gorm"
)

type KeyRotationService interface {
	ListJWKS(ctx context.Context, tenantID int64) ([]JWKKeyDTO, error)
	GetActiveSigningKey(ctx context.Context, tenantID int64) (*SigningKey, error)

	// ListKeys returns the metadata operators need to see what is signing tokens.
	// It never returns private key material.
	ListKeys(ctx context.Context, tenantID int64) ([]SigningKeyResponseDTO, error)

	// Rotate mints and persists a new global signing key and installs it.
	Rotate(ctx context.Context) error

	// Retire takes a key out of the published key set. Tokens already signed with
	// it stop verifying once it leaves JWKS, so this is for keys whose tokens have
	// aged out.
	Retire(ctx context.Context, kid string) error

	// MarkCompromised is the emergency control: the key stops being published at
	// once, stops signing and verifying on this replica at once and on the others
	// within SigningKeySyncInterval, accepting that live tokens signed with it
	// break. If it was signing, a fresh key is rotated in to replace it.
	MarkCompromised(ctx context.Context, kid string) error

	// SyncKeys makes this process's key set equal the shared active rows, so a
	// change made on another replica takes effect here.
	SyncKeys(ctx context.Context) error

	// RotateIfDue takes one step of scheduled rotation (PLT-039): publish the
	// next key once the signer is period old, make it sign once relying
	// parties have had time to fetch it. Only one replica acts at a time.
	RotateIfDue(ctx context.Context, period time.Duration) error
}

// SigningKeyResponseDTO is the operator-facing view of a signing key. It
// deliberately has no field for PrivateKeyEncrypted: the management surface must
// not be able to read key material back out, encrypted or not.
type SigningKeyResponseDTO struct {
	KID       string `json:"kid"`
	Algorithm string `json:"algorithm"`
	Use       string `json:"use"`
	Status    string `json:"status"`
	// Signing marks the key this replica signs new tokens with; the others only
	// verify. The console offers no "retire" for it (UIX-006).
	Signing      bool    `json:"signing"`
	PublicKeyPEM string  `json:"public_key_pem"`
	RotatedAt    *string `json:"rotated_at,omitempty"`
	ExpiresAt    *string `json:"expires_at,omitempty"`
	CreatedAt    string  `json:"created_at"`
}

type keyRotationService struct {
	repo  SigningKeyRepository
	db    *gorm.DB
	audit *auditlog.Recorder
}

// KeyRotationServiceDeps are the collaborators of the key rotation service.
type KeyRotationServiceDeps struct {
	Repo SigningKeyRepository
	// DB enables Rotate, which writes a new row and installs the key; without
	// it rotation answers "not available".
	DB *gorm.DB
	// Audit is required: rotate, retire and compromise record their own rows.
	Audit *auditlog.Recorder
}

// NewKeyRotationService builds the service.
func NewKeyRotationService(d KeyRotationServiceDeps) (KeyRotationService, error) {
	if d.Audit == nil {
		return nil, errors.New("oauth: key rotation service needs an audit recorder")
	}
	return &keyRotationService{repo: d.Repo, db: d.DB, audit: d.Audit}, nil
}

// record writes a signing-key audit row. The keys are global, so the row goes
// to the operator's own tenant, as the route backstop wrote it.
func (s *keyRotationService) record(ctx context.Context, action, kid string, after map[string]any, err error) {
	var tenantID int64
	if t := middleware.AuthFromContext(ctx).Tenant; t != nil {
		tenantID = t.TenantID
	}
	s.audit.Record(ctx, auditlog.Event{
		TenantID: tenantID, Action: "signing_key." + action, ResourceType: "signing_key",
		ResourceID: kid, Change: auditlog.Change{After: after}, Err: err,
	})
}

func (s *keyRotationService) ListKeys(ctx context.Context, tenantID int64) ([]SigningKeyResponseDTO, error) {
	ctx, span := tracer.Start(ctx, "signing_keys.list")
	defer span.End()

	keys, err := s.repo.FindActiveByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list signing keys failed")
		return nil, apperror.NewInternal("list signing keys", err)
	}

	out := make([]SigningKeyResponseDTO, 0, len(keys))
	for _, k := range keys {
		dto := SigningKeyResponseDTO{
			KID:          k.KID,
			Algorithm:    k.Algorithm,
			Use:          k.Use,
			Status:       k.Status,
			Signing:      k.KID == jwtplatform.ActiveKID(),
			PublicKeyPEM: k.PublicKeyPEM,
			CreatedAt:    k.CreatedAt.UTC().Format(time.RFC3339),
		}
		if k.RotatedAt != nil {
			dto.RotatedAt = ptr.Ptr(k.RotatedAt.UTC().Format(time.RFC3339))
		}
		if k.ExpiresAt != nil {
			dto.ExpiresAt = ptr.Ptr(k.ExpiresAt.UTC().Format(time.RFC3339))
		}
		out = append(out, dto)
	}

	span.SetStatus(codes.Ok, "")
	return out, nil
}

func (s *keyRotationService) Rotate(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "signing_keys.rotate")
	defer span.End()

	if s.db == nil {
		span.SetStatus(codes.Error, "no database handle")
		return apperror.NewInternal("signing key rotation is not available", errNoKeyDatabase)
	}
	previous := jwtplatform.ActiveKID()
	if err := rotateGlobalSigningKey(ctx, s.repo); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "rotation failed")
		return apperror.NewInternal("rotate signing key", err)
	}
	kid := jwtplatform.ActiveKID()
	s.record(ctx, "rotate", kid, map[string]any{"kid": kid, "previous_kid": previous}, nil)
	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *keyRotationService) Retire(ctx context.Context, kid string) error {
	ctx, span := tracer.Start(ctx, "signing_keys.retire")
	defer span.End()

	if err := s.guardRetire(ctx, kid); err != nil {
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if err := s.repo.RetireByKID(ctx, kid); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "retire failed")
		return apperror.NewInternal("retire signing key", err)
	}
	// The row is retired from here on, so a failed reload still leaves a row,
	// marked failure.
	after := map[string]any{"status": "retired"}
	// Stop verifying it here now; other replicas follow on their next sync.
	if err := syncSigningKeys(ctx, s.repo); err != nil {
		s.record(ctx, "retire", kid, after, err)
		span.RecordError(err)
		span.SetStatus(codes.Error, "reload keys failed")
		return apperror.NewInternal("reload signing keys", err)
	}
	s.record(ctx, "retire", kid, after, nil)
	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *keyRotationService) MarkCompromised(ctx context.Context, kid string) error {
	ctx, span := tracer.Start(ctx, "signing_keys.mark_compromised")
	defer span.End()

	// No last-key guard here on purpose. Refusing to disown a key because it is
	// the only one would keep a KNOWN-compromised key signing and verifying, which
	// is strictly worse than an outage the operator can end by rotating.
	wasSigner := kid == jwtplatform.ActiveKID()
	if err := s.repo.MarkCompromised(ctx, kid); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "mark compromised failed")
		return apperror.NewInternal("mark signing key compromised", err)
	}
	// A compromised signer is replaced by a fresh key, not by an older one. The
	// row is already disowned, so if rotation fails the reload below still stops
	// this process signing and verifying with it.
	after := map[string]any{"status": "compromised", "was_signing": wasSigner}
	if wasSigner {
		err := rotateGlobalSigningKey(ctx, s.repo)
		if err == nil {
			after["replaced_by"] = jwtplatform.ActiveKID()
			s.record(ctx, "mark_compromised", kid, after, nil)
			span.SetStatus(codes.Ok, "")
			return nil
		}
		slog.ErrorContext(ctx, "compromised signing key: rotation failed; falling back to the next active key", "kid", logging.Sanitize(kid), "error", logging.Sanitize(err.Error()))
	}
	if err := syncSigningKeys(ctx, s.repo); err != nil {
		s.record(ctx, "mark_compromised", kid, after, err)
		span.RecordError(err)
		span.SetStatus(codes.Error, "reload keys failed")
		return apperror.NewInternal("reload signing keys", err)
	}
	s.record(ctx, "mark_compromised", kid, after, nil)
	span.SetStatus(codes.Ok, "")
	return nil
}

// guardRetire refuses a retire that would break live tokens:
//   - the only remaining active key: the published key set would be empty
//     while tokens are still being issued;
//   - the signer: tokens minted a second ago would stop verifying;
//   - a key that stopped signing too recently: tokens it signed may still be
//     valid until retireNotBefore (PLT-039). MarkCompromised is the path for
//     a key that must go at once.
func (s *keyRotationService) guardRetire(ctx context.Context, kid string) error {
	keys, err := s.repo.FindActiveByTenantID(ctx, 0)
	if err != nil {
		return apperror.NewInternal("list active signing keys", err)
	}
	if len(keys) == 0 || (len(keys) == 1 && keys[0].KID == kid) {
		return apperror.NewConflict("refusing to retire the last active signing key; rotate first")
	}
	if kid == jwtplatform.ActiveKID() {
		return apperror.NewConflict("refusing to retire the key that is signing tokens; rotate first")
	}
	for i := 1; i < len(keys); i++ { // newest first: keys[i] stopped signing when keys[i-1] started
		if keys[i].KID != kid {
			continue
		}
		if until := retireNotBefore(keys[i-1].CreatedAt); time.Now().Before(until) {
			return apperror.NewConflict(fmt.Sprintf(
				"refusing to retire a key whose tokens may still be valid; it can be retired from %s, or marked compromised to remove it now",
				until.UTC().Format(time.RFC3339)))
		}
	}
	return nil
}

func (s *keyRotationService) RotateIfDue(ctx context.Context, period time.Duration) error {
	ctx, span := tracer.Start(ctx, "signing_keys.rotate_if_due")
	defer span.End()

	if s.db == nil {
		span.SetStatus(codes.Error, "no database handle")
		return apperror.NewInternal("scheduled signing key rotation is not available", errNoKeyDatabase)
	}
	var kid string
	var stepErr error
	now := time.Now()
	if _, err := database.RunExclusive(ctx, s.db, signingKeyRotationLockKey, func() {
		kid, stepErr = rotateIfDue(ctx, s.repo, period, now)
	}); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "rotation lock failed")
		return apperror.NewInternal("take the signing key rotation lock", err)
	}
	if kid != "" { // a system action: no operator in ctx, so no tenant
		s.record(ctx, "scheduled_rotate", kid, map[string]any{
			"kid": kid, "signs_from": now.Add(signingKeyPublishLead).UTC().Format(time.RFC3339),
		}, stepErr)
	}
	if stepErr != nil {
		span.RecordError(stepErr)
		span.SetStatus(codes.Error, "scheduled rotation failed")
		return apperror.NewInternal("scheduled signing key rotation", stepErr)
	}
	span.SetStatus(codes.Ok, "")
	return nil
}

func (s *keyRotationService) SyncKeys(ctx context.Context) error {
	return syncSigningKeys(ctx, s.repo)
}

func (s *keyRotationService) ListJWKS(ctx context.Context, tenantID int64) ([]JWKKeyDTO, error) {
	ctx, span := tracer.Start(ctx, "signing_keys.list_jwks")
	defer span.End()

	keys, err := s.repo.FindActiveByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list jwks failed")
		return nil, err
	}

	jwks := make([]JWKKeyDTO, 0, len(keys))
	for _, k := range keys {
		jwk, err := pemToJWK(k.PublicKeyPEM, k.KID, k.Algorithm, k.Use)
		if err != nil {
			// Skip keys that cannot be serialised (e.g. unsupported algorithm).
			continue
		}
		jwks = append(jwks, jwk)
	}

	span.SetStatus(codes.Ok, "")
	return jwks, nil
}

func (s *keyRotationService) GetActiveSigningKey(ctx context.Context, tenantID int64) (*SigningKey, error) {
	ctx, span := tracer.Start(ctx, "signing_keys.get_active")
	defer span.End()

	keys, err := s.repo.FindActiveByTenantID(ctx, tenantID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "get active signing key failed")
		return nil, err
	}
	now := time.Now()
	for i := range keys { // newest first; a key published ahead does not sign yet
		if !keys[i].CreatedAt.After(now) {
			span.SetStatus(codes.Ok, "")
			return &keys[i], nil
		}
	}
	err = fmt.Errorf("no active signing key for tenant %d", tenantID)
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return nil, err
}

// pemToJWK converts a PEM-encoded RSA public key into a JWKKeyDTO.
// Non-RSA algorithms are not yet supported and return an error so callers can skip them.
func pemToJWK(pemStr, kid, alg, use string) (JWKKeyDTO, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return JWKKeyDTO{}, fmt.Errorf("pemToJWK: failed to decode PEM block")
	}

	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return JWKKeyDTO{}, fmt.Errorf("pemToJWK: failed to parse public key: %w", err)
	}

	rsaKey, ok := pub.(*rsa.PublicKey)
	if !ok {
		return JWKKeyDTO{}, fmt.Errorf("pemToJWK: algorithm %s is not RSA; EC/EdDSA JWK serialisation not yet implemented", alg)
	}

	resolvedKid := kid
	if resolvedKid == "" {
		h := sha256.Sum256(block.Bytes)
		resolvedKid = base64.RawURLEncoding.EncodeToString(h[:])
	}

	return JWKKeyDTO{
		Kty: "RSA",
		Use: use,
		Kid: resolvedKid,
		N:   base64.RawURLEncoding.EncodeToString(rsaKey.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaKey.E)).Bytes()),
	}, nil
}
