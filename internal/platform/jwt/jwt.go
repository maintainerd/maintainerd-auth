package jwt

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/maintainerd/maintainerd-auth/internal/platform/clock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// Security constants for SOC2/ISO27001 compliance
const (
	// Token expiration times (SOC2 CC6.3 - Logical Access Controls)
	AccessTokenTTL  = 15 * time.Minute   // Short-lived access tokens
	IDTokenTTL      = 1 * time.Hour      // ID tokens for user info
	RefreshTokenTTL = 7 * 24 * time.Hour // 7 days max for refresh tokens

	// Security parameters
	MinKeySize = 2048 // Minimum RSA key size (ISO27001 A.10.1.1)
	JTILength  = 32   // JTI entropy length
)

// tokenValidationLeeway is the clock-skew tolerance applied when THIS server
// validates exp/nbf on tokens it issued.
//
// It is a small FIXED value, not a per-tenant setting. The previous design read
// the tenant's clock_skew_leeway_seconds into a process-global var per request
// (SetTokenLeeway) and every validation read that global — last-writer-wins, so
// one tenant's 300s leeway silently governed another tenant's validation. That
// is a tenant-isolation break and a nondeterministic weakening of token expiry.
//
// The isolation fix is also the compliant one (RFC 7519 §4.1.4: "some small
// leeway, usually no more than a few minutes"): issuer clock == validator clock
// here, so real skew is ~0. 30s only absorbs NTP jitter across HA instances of
// this server. Genuine clock skew is a RESOURCE-SERVER concern — external
// validators apply their own leeway when validating via JWKS; the tenant's
// configured value is advisory guidance for THEM, not input to this path.
const tokenValidationLeeway = 30 * time.Second

// GenerateSecureID generates a cryptographically secure random ID
// Complies with SOC2 CC6.1 and ISO27001 A.10.1.1
func GenerateSecureID() string {
	bytes := make([]byte, 16)
	mustReadRandom(bytes)
	return hex.EncodeToString(bytes)
}

// retiredKey holds a public key that has been rotated out but may still be
// needed to verify tokens whose refresh window has not yet expired.
type retiredKey struct {
	kid       string
	pubKey    *rsa.PublicKey
	retiredAt time.Time
}

type keyStore struct {
	mu sync.RWMutex

	activePrivKey *rsa.PrivateKey
	activePubKey  *rsa.PublicKey
	activeKID     string
	retiringKeys  []retiredKey
	// privateRing: every key of the set whose private key this process holds,
	// newest first (see InstallPrivateKeyRing).
	privateRing []PrivateKeyEntry
}

var defaultKeyStore = &keyStore{}

// PublicKeyEntry is a KID-tagged public key returned by GetAllPublicKeys.
type PublicKeyEntry struct {
	KID    string
	PubKey *rsa.PublicKey
}

func (ks *keyStore) publicKey() *rsa.PublicKey {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	return ks.activePubKey
}

func (ks *keyStore) allPublicKeys() []PublicKeyEntry {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	out := make([]PublicKeyEntry, 0, 1+len(ks.retiringKeys))
	if ks.activePubKey != nil {
		out = append(out, PublicKeyEntry{KID: ks.activeKID, PubKey: ks.activePubKey})
	}
	for _, rk := range ks.retiringKeys {
		out = append(out, PublicKeyEntry{KID: rk.kid, PubKey: rk.pubKey})
	}
	return out
}

func (ks *keyStore) rotate(newKey *rsa.PrivateKey, newKID string, now time.Time) {
	ks.mu.Lock()
	defer ks.mu.Unlock()

	if ks.activePubKey != nil {
		ks.retiringKeys = append(ks.retiringKeys, retiredKey{
			kid:       ks.activeKID,
			pubKey:    ks.activePubKey,
			retiredAt: now,
		})
	}

	cutoff := now.Add(-RefreshTokenTTL)
	live := ks.retiringKeys[:0]
	for _, rk := range ks.retiringKeys {
		if rk.retiredAt.After(cutoff) {
			live = append(live, rk)
		}
	}
	ks.retiringKeys = live

	ks.activePrivKey = newKey
	ks.activePubKey = &newKey.PublicKey
	ks.activeKID = newKID
}

func (ks *keyStore) install(privKey *rsa.PrivateKey, pubKey *rsa.PublicKey, kid string) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.activePrivKey = privKey
	ks.activePubKey = pubKey
	ks.activeKID = kid
	ks.retiringKeys = nil
}

// replace swaps in a whole key set: signer signs (nil disables signing) and,
// with verifyOnly, verifies. Unlike install it is the full truth, not a seed.
func (ks *keyStore) replace(signer *rsa.PrivateKey, kid string, verifyOnly []PublicKeyEntry) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.activePrivKey = signer
	ks.activePubKey = nil
	if signer != nil {
		ks.activePubKey = &signer.PublicKey
	}
	ks.activeKID = kid
	ks.retiringKeys = make([]retiredKey, 0, len(verifyOnly))
	for _, e := range verifyOnly {
		ks.retiringKeys = append(ks.retiringKeys, retiredKey{kid: e.KID, pubKey: e.PubKey})
	}
}

func (ks *keyStore) reset() {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.activePrivKey = nil
	ks.activePubKey = nil
	ks.activeKID = ""
	ks.retiringKeys = nil
	ks.privateRing = nil
}

func (ks *keyStore) hasPublicKey() bool {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	return ks.activePubKey != nil || len(ks.retiringKeys) > 0
}

func (ks *keyStore) signingKey() (*rsa.PrivateKey, string) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	return ks.activePrivKey, ks.activeKID
}

func (ks *keyStore) verificationKey(kid string) (*rsa.PublicKey, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()

	if kid == "" || kid == ks.activeKID {
		return ks.activePubKey, nil
	}
	for _, rk := range ks.retiringKeys {
		if rk.kid == kid {
			return rk.pubKey, nil
		}
	}
	return nil, fmt.Errorf("unknown key ID: %v", kid)
}

func activeSigningKeyForTest() (*rsa.PrivateKey, string) {
	return defaultKeyStore.signingKey()
}

type JTIDenylistChecker func(ctx context.Context, jti string) (bool, error)

var jtiChecker struct {
	mu      sync.RWMutex
	checker JTIDenylistChecker
}

// ErrRevocationUnknown means a token is otherwise valid but whether it was
// revoked could not be read. The token stays refused, but the fault is the
// server's: a caller told "invalid token" would sign its user out (PLT-054).
var ErrRevocationUnknown = errors.New("token revocation check failed")

// SetJTIChecker configures the optional denylist lookup used by ValidateToken.
func SetJTIChecker(checker JTIDenylistChecker) {
	jtiChecker.mu.Lock()
	defer jtiChecker.mu.Unlock()
	jtiChecker.checker = checker
}

// ResetJTIChecker clears the token denylist lookup.
func ResetJTIChecker() {
	SetJTIChecker(nil)
}

func getJTIChecker() JTIDenylistChecker {
	jtiChecker.mu.RLock()
	defer jtiChecker.mu.RUnlock()
	return jtiChecker.checker
}

// GetPublicKey returns the active RSA public key used for JWT verification.
// Returns nil if InitJWTKeys has not been called.
func GetPublicKey() *rsa.PublicKey {
	return defaultKeyStore.publicKey()
}

// GetAllPublicKeys returns the active key followed by any retiring keys that
// are still within the refresh-token validity window. The JWKS endpoint calls
// this so that clients can verify tokens signed by recently rotated keys.
func GetAllPublicKeys() []PublicKeyEntry {
	return defaultKeyStore.allPublicKeys()
}

// RotateKeys generates a fresh RSA-2048 key pair, promotes the current active
// key to the retiring list, and prunes any retiring keys older than
// RefreshTokenTTL (tokens signed with them cannot be valid any more).
var generateRSAKey = rsa.GenerateKey

func RotateKeys() error {
	newKey, err := generateRSAKey(rand.Reader, MinKeySize)
	if err != nil {
		return fmt.Errorf("jwt: generate rotation key: %w", err)
	}
	defaultKeyStore.rotate(newKey, GenerateSecureID(), time.Now())
	return nil
}

// generateSecureJTI creates a cryptographically secure unique token identifier
// Complies with SOC2 CC6.1 and ISO27001 A.10.1.1
func generateSecureJTI() string {
	bytes := make([]byte, JTILength)
	mustReadRandom(bytes)

	// Create deterministic hash for uniqueness validation
	hash := sha256.Sum256(bytes)
	return hex.EncodeToString(hash[:16]) // 32 character hex string
}

func mustReadRandom(dst []byte) {
	if _, err := io.ReadFull(rand.Reader, dst); err != nil {
		panic(fmt.Errorf("jwt: read secure random bytes: %w", err))
	}
}

// validateKeyStrength ensures RSA keys meet minimum security requirements
// Complies with ISO27001 A.10.1.1 (Key management policy)
func validateKeyStrength(key *rsa.PrivateKey) error {
	if key.Size()*8 < MinKeySize {
		return fmt.Errorf("RSA key size %d bits is below minimum required %d bits", key.Size()*8, MinKeySize)
	}
	return nil
}

func InitJWTKeys() error {
	var err error

	// Validate environment variables are not empty
	if len(config.JWTPrivateKey) == 0 {
		return errors.New("JWT_PRIVATE_KEY environment variable is required")
	}
	if len(config.JWTPublicKey) == 0 {
		return errors.New("JWT_PUBLIC_KEY environment variable is required")
	}

	// Parse private key with security validation
	privKey, err := jwtlib.ParseRSAPrivateKeyFromPEM(config.JWTPrivateKey)
	if err != nil {
		return fmt.Errorf("failed to parse private key: %w", err)
	}

	// Validate key strength (SOC2/ISO27001 compliance)
	if err := validateKeyStrength(privKey); err != nil {
		return fmt.Errorf("private key security validation failed: %w", err)
	}

	// Parse public key
	pubKey, err := jwtlib.ParseRSAPublicKeyFromPEM(config.JWTPublicKey)
	if err != nil {
		return fmt.Errorf("failed to parse public key: %w", err)
	}

	// Validate key pair consistency
	if privKey.N.Cmp(pubKey.N) != 0 || privKey.E != pubKey.E {
		return errors.New("private and public keys do not form a valid key pair")
	}

	defaultKeyStore.install(privKey, pubKey, EnvKeyID())

	return nil
}

// ResetJWTKeys clears the cached JWT signing keys.
// Intended for testing only.
func ResetJWTKeys() {
	defaultKeyStore.reset()
}

// EnvKeyID is the kid of the JWT_PRIVATE_KEY key pair.
func EnvKeyID() string {
	return config.GetEnvOrDefault("JWT_KEY_ID", "maintainerd-auth-key-1")
}

// ParseSigningKeyPEM parses a PEM RSA private key and enforces MinKeySize.
func ParseSigningKeyPEM(privPEM []byte) (*rsa.PrivateKey, error) {
	privKey, err := jwtlib.ParseRSAPrivateKeyFromPEM(privPEM)
	if err != nil {
		return nil, fmt.Errorf("jwt: parse private key from PEM: %w", err)
	}
	if err := validateKeyStrength(privKey); err != nil {
		return nil, err
	}
	return privKey, nil
}

// InstallKeySet replaces this process's whole key set with the signing_keys
// table's active rows: signer (nil when no active row can sign) plus every other
// active key for verification only. Keys missing from the set stop verifying,
// which is how a retired or compromised key is disowned.
func InstallKeySet(signer *rsa.PrivateKey, kid string, verifyOnly []PublicKeyEntry) {
	defaultKeyStore.replace(signer, kid, verifyOnly)
}

// PrivateKeyEntry is a key of the shared set whose private key this process
// holds, with when it was created.
type PrivateKeyEntry struct {
	KID       string
	Key       *rsa.PrivateKey
	CreatedAt time.Time
}

// InstallPrivateKeyRing records every key of the set whose private key this
// process holds, newest first. Tokens never sign with it; the SAML service
// provider uses it to roll its key over (IDP-018): a new key is published as
// the "next" SP key before it signs, and older keys still decrypt.
func InstallPrivateKeyRing(keys []PrivateKeyEntry) {
	defaultKeyStore.mu.Lock()
	defer defaultKeyStore.mu.Unlock()
	defaultKeyStore.privateRing = append([]PrivateKeyEntry(nil), keys...)
}

// PrivateKeyRing returns a copy of the ring InstallPrivateKeyRing recorded.
func PrivateKeyRing() []PrivateKeyEntry {
	defaultKeyStore.mu.RLock()
	defer defaultKeyStore.mu.RUnlock()
	return append([]PrivateKeyEntry(nil), defaultKeyStore.privateRing...)
}

// ActiveSigningKey returns the private key currently signing tokens and its
// kid. The SAML service provider signs with it too (IDP-018, Keycloak's realm
// key model), so it rotates with the signing-key lifecycle. nil before keys load.
func ActiveSigningKey() (*rsa.PrivateKey, string) {
	return defaultKeyStore.signingKey()
}

// ActiveKID returns the kid currently signing tokens in this process.
func ActiveKID() string {
	_, kid := defaultKeyStore.signingKey()
	return kid
}

var keyRefresher struct {
	mu sync.RWMutex
	fn func(ctx context.Context) bool
}

// SetKeyRefresher registers a reload of the key set, run when a token carries a
// kid this process does not hold (another replica rotated). It returns whether
// it reloaded, and must rate-limit itself: any caller can send a random kid.
func SetKeyRefresher(fn func(ctx context.Context) bool) {
	keyRefresher.mu.Lock()
	defer keyRefresher.mu.Unlock()
	keyRefresher.fn = fn
}

// verificationKeyWithRefresh looks kid up, reloading the key set once on a miss.
func verificationKeyWithRefresh(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	key, err := defaultKeyStore.verificationKey(kid)
	if err == nil {
		return key, nil
	}
	keyRefresher.mu.RLock()
	fn := keyRefresher.fn
	keyRefresher.mu.RUnlock()
	if fn == nil || !fn(ctx) {
		return nil, err
	}
	return defaultKeyStore.verificationKey(kid)
}

// AccessTokenOptions carries optional per-issuance parameters for access tokens.
type AccessTokenOptions struct {
	// DPoPThumbprint is the RFC 7638 JWK thumbprint of the client's DPoP key.
	// When non-empty, the token will contain a cnf.jkt claim and must be
	// presented with a matching DPoP proof on each resource request (RFC 9449).
	DPoPThumbprint string

	// AccessTokenTTL overrides the default AccessTokenTTL when > 0.
	// Used for per-client token lifetime configuration.
	AccessTokenTTL time.Duration

	// AMR is the list of Authentication Methods References (RFC 8176).
	AMR []string

	// ACR is the Authentication Context Class Reference.
	ACR string

	// SessionID is the opaque session identifier associated with this token.
	SessionID string

	// AuthTime is when the user last proved a factor (login or step-up), stamped
	// as auth_time. Step-up freshness is measured from it, never from iat: iat
	// resets on every refresh, so it would make one old MFA look fresh forever.
	// Zero omits the claim, and the step-up gates then treat the token as stale.
	AuthTime time.Time

	// Service identifies a service principal for client_credentials tokens.
	Service string

	// SubjectType classifies the token subject, for example "user" or "service".
	SubjectType string

	// SigningAlgorithm selects the JWT signing algorithm for this token.
	// Supported by the current key store: RS256 and PS256.
	SigningAlgorithm string

	// TenantUUID is the tenant this token is issued for. Its VALUE is the
	// tenant's opaque external UUID, never the internal PK (least-disclosure,
	// RFC 9068 §6), and it is stamped into the reserved `tenant_id` claim.
	//
	// It is a first-class field rather than an ExtraClaims entry because
	// `tenant_id` is what middleware and the gRPC interceptor scope authorization
	// on: a caller that could set it through the generic extra-claims map could
	// mint a token for any tenant. Setting it here applies it AFTER ExtraClaims,
	// so a caller-supplied `tenant_id` can never win.
	TenantUUID string

	// ExtraClaims are merged into the access token after standard claims.
	ExtraClaims map[string]any

	// Clock stamps iat/nbf/exp. Nil is the wall clock.
	Clock clock.Clock
}

// RefreshTokenOptions carries optional per-issuance parameters for refresh tokens.
type RefreshTokenOptions struct {
	// RefreshTokenTTL overrides the default RefreshTokenTTL when > 0.
	RefreshTokenTTL time.Duration

	// SigningAlgorithm selects the JWT signing algorithm for this token.
	// Supported with the current RSA key store: RS256 and PS256.
	SigningAlgorithm string

	// FamilyID groups rotated refresh tokens so reuse can revoke descendants.
	FamilyID string

	// SessionID binds the refresh token to the server-side session that
	// authenticated it. Without it a refresh token outlives every revocation
	// control — logout, password change/reset and "sign out everywhere" all
	// revoke SESSIONS, so a token that is not session-bound simply mints a new
	// one and the attacker is never evicted.
	SessionID string

	// AMR is the list of Authentication Methods References (RFC 8176) to
	// carry through refresh, so the step-up context survives token rotation.
	AMR []string

	// ACR is the Authentication Context Class Reference to carry through
	// refresh, preserving the step-up level across token rotation.
	ACR string

	// AuthTime is the original authentication time, carried through refresh so
	// rotation never makes the session look freshly authenticated.
	AuthTime time.Time

	// Clock stamps iat/nbf/exp. Nil is the wall clock.
	Clock clock.Clock
}

// GenerateAccessToken is the standard (Bearer) entry point for access token
// issuance. Use GenerateAccessTokenWithOptions when DPoP binding is needed.
func GenerateAccessToken(
	userId string,
	scope string,
	issuer string,
	audience string,
	clientID string,
	providerID string,
) (string, error) {
	return GenerateAccessTokenWithContext(context.Background(), userId, scope, issuer, audience, clientID, providerID)
}

// GenerateAccessTokenWithContext is the context-aware entry point for access
// token issuance so JWT spans remain parented to the request span.
func GenerateAccessTokenWithContext(
	ctx context.Context,
	userId string,
	scope string,
	issuer string,
	audience string,
	clientID string,
	providerID string,
) (string, error) {
	return GenerateAccessTokenWithOptionsContext(ctx, userId, scope, issuer, audience, clientID, providerID, nil)
}

// GenerateAccessTokenWithOptions issues an access token and optionally binds
// it to a DPoP key via the cnf.jkt claim (RFC 9449 §6.1).
func GenerateAccessTokenWithOptions(
	userId string,
	scope string,
	issuer string,
	audience string,
	clientID string,
	providerID string,
	opts *AccessTokenOptions,
) (string, error) {
	return GenerateAccessTokenWithOptionsContext(context.Background(), userId, scope, issuer, audience, clientID, providerID, opts)
}

// GenerateAccessTokenWithOptionsContext issues an access token using the caller
// context for tracing.
func GenerateAccessTokenWithOptionsContext(
	ctx context.Context,
	userId string,
	scope string,
	issuer string,
	audience string,
	clientID string,
	providerID string,
	opts *AccessTokenOptions,
) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, span := otel.Tracer("jwt").Start(ctx, "jwt.generate_access_token")
	defer span.End()
	span.SetAttributes(
		attribute.String("user_id", userId),
		attribute.String("issuer", issuer),
		attribute.String("audience", audience),
		attribute.String("client_id", clientID),
	)
	// Input validation (SOC2 CC6.1 - Logical Access Controls)
	if strings.TrimSpace(userId) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("userId cannot be empty")
	}
	if strings.TrimSpace(issuer) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("issuer cannot be empty")
	}
	if strings.TrimSpace(audience) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("audience cannot be empty")
	}
	if strings.TrimSpace(clientID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("clientID cannot be empty")
	}
	if strings.TrimSpace(providerID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("providerID cannot be empty")
	}

	// Generate secure JTI (ISO27001 A.10.1.1)
	jti := generateSecureJTI()

	var clk clock.Clock
	if opts != nil {
		clk = opts.Clock
	}
	now := clock.Now(clk)
	ttl := AccessTokenTTL
	if opts != nil && opts.AccessTokenTTL > 0 {
		ttl = opts.AccessTokenTTL
	}
	claims := jwtlib.MapClaims{
		// Standard JWT claims (RFC 7519)
		"sub": userId,
		"aud": audience,
		"iss": issuer,
		"iat": jwtlib.NewNumericDate(now),
		"exp": jwtlib.NewNumericDate(now.Add(ttl)),
		"nbf": jwtlib.NewNumericDate(now),
		"jti": jti, // Secure unique identifier

		// OAuth2 claims
		"scope":      scope,
		"token_type": "access_token",

		// Auth client identification claims
		"client_id":   clientID,
		"provider_id": providerID,
	}
	// Bind to the client's DPoP key when a thumbprint was provided (RFC 9449 §6.1).
	if opts != nil && opts.DPoPThumbprint != "" {
		claims["cnf"] = map[string]string{"jkt": opts.DPoPThumbprint}
		claims["token_type"] = "DPoP"
	}
	if opts != nil && len(opts.AMR) > 0 {
		claims["amr"] = opts.AMR
	}
	if opts != nil && opts.ACR != "" {
		claims["acr"] = opts.ACR
	}
	if opts != nil && opts.SessionID != "" {
		claims["sid"] = opts.SessionID
	}
	if opts != nil && opts.Service != "" {
		claims["svc"] = opts.Service
	}
	if opts != nil && opts.SubjectType != "" {
		claims["sub_type"] = opts.SubjectType
	}
	if opts != nil {
		// ExtraClaims is also how this server stamps its own claims, so it is NOT
		// filtered here. Client-configured mappers are sanitized at the boundary
		// where they are read — see jwt.SanitizeClientClaimMappers.
		for k, v := range opts.ExtraClaims {
			claims[k] = v
		}
		// Applied last so the issuer's tenant binding always beats anything that
		// reached ExtraClaims under the same name.
		if tenant := strings.TrimSpace(opts.TenantUUID); tenant != "" {
			claims["tenant_id"] = tenant
		}
		if !opts.AuthTime.IsZero() {
			claims["auth_time"] = jwtlib.NewNumericDate(opts.AuthTime)
		}
	}

	alg := ""
	if opts != nil {
		alg = opts.SigningAlgorithm
	}
	// RFC 9068 §2.1: typ at+jwt keeps an access token from being accepted where
	// an ID token (typ JWT) is expected, and vice versa.
	tok, err := generateTokenWithAlgorithm(claims, alg, "at+jwt")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "generate access token failed")
		return "", err
	}
	span.SetStatus(codes.Ok, "")
	return tok, nil
}

// UserProfile is the end-user data an ID token or userinfo response can carry.
// Claims renders it under the OIDC Core §5.1 standard claim names.
type UserProfile struct {
	Email               string
	EmailVerified       bool
	PhoneNumber         string
	PhoneNumberVerified bool
	Name                string
	GivenName           string
	FamilyName          string
	MiddleName          string
	PreferredUsername   string
	Picture             string
	Birthdate           string // YYYY-MM-DD
	Gender              string
	Zoneinfo            string
	Locale              string
	UpdatedAt           int64 // seconds since the epoch
	// Address is the structured address claim (Core §5.1.1).
	Address map[string]any
}

// Claims returns the profile under the OIDC Core §5.1 names, leaving out what
// is empty. It is the one mapping both the ID token and userinfo use, so the
// two always agree.
func (p *UserProfile) Claims() map[string]any {
	c := map[string]any{}
	if p == nil {
		return c
	}
	for name, v := range map[string]string{
		"name": p.Name, "given_name": p.GivenName, "family_name": p.FamilyName,
		"middle_name": p.MiddleName, "preferred_username": p.PreferredUsername,
		"picture": p.Picture, "birthdate": p.Birthdate, "gender": p.Gender,
		"zoneinfo": p.Zoneinfo, "locale": p.Locale,
	} {
		if v != "" {
			c[name] = v
		}
	}
	if p.Email != "" {
		c["email"] = p.Email
		c["email_verified"] = p.EmailVerified
	}
	if p.PhoneNumber != "" {
		c["phone_number"] = p.PhoneNumber
		c["phone_number_verified"] = p.PhoneNumberVerified
	}
	if p.UpdatedAt > 0 {
		c["updated_at"] = p.UpdatedAt
	}
	if len(p.Address) > 0 {
		c["address"] = p.Address
	}
	return c
}

// defaultScopeClaimMap is the standard OIDC scope → claim mapping
// (OpenID Connect Core 1.0 §5.4). Clients may override this via ScopeClaimMappings.
var defaultScopeClaimMap = map[string][]string{
	"profile": {
		"name", "family_name", "given_name", "middle_name", "nickname",
		"preferred_username", "profile", "picture", "website", "gender",
		"birthdate", "zoneinfo", "locale", "updated_at",
	},
	"email":   {"email", "email_verified"},
	"phone":   {"phone_number", "phone_number_verified"},
	"address": {"address"},
}

// ScopedClaims keeps the claims the scopes release under the default
// §5.4 mapping; userinfo uses it so it releases what the ID token does.
func ScopedClaims(claims map[string]any, scopes []string) map[string]any {
	allowed := buildAllowedClaimsSet(&IDTokenParams{RequestedScopes: scopes})
	out := make(map[string]any, len(claims))
	for k, v := range claims {
		if _, ok := allowed[k]; ok {
			out[k] = v
		}
	}
	return out
}

// IDTokenParams carries optional scope-filtering and custom claim data for
// ID token generation. Pass nil to get the legacy behaviour (all claims).
type IDTokenParams struct {
	// RequestedScopes is the set of scopes the client requested.
	// When non-nil, only claims mapped to these scopes are included.
	RequestedScopes []string
	// ScopeClaimMappings overrides defaultScopeClaimMap for this client.
	ScopeClaimMappings map[string][]string
	// ExtraClaims are static custom claims merged into the token last.
	ExtraClaims map[string]any
	// AMR is the list of Authentication Methods References (RFC 8176).
	// e.g. ["pwd"], ["pwd", "otp"], ["webauthn"]
	AMR []string
	// ACR is the Authentication Context Class Reference.
	// "1" = single-factor, "2" = multi-factor.
	ACR string
	// SigningAlgorithm selects the JWT signing algorithm for this token.
	// Supported by the current key store: RS256 and PS256.
	SigningAlgorithm string

	// AuthTime is when the end user actually authenticated — the moment the
	// session was established, not the moment this token was minted.
	//
	// OIDC Core §2 defines auth_time as "time when the End-User authentication
	// occurred", and it is the ONLY input a relying party has for enforcing
	// max_age. Stamping issuance time instead makes every token look freshly
	// authenticated, so an RP asking for max_age=300 can never detect an
	// hours-old session and re-prompt. Zero falls back to now, which is correct
	// only on paths that mint a token as part of the authentication itself.
	AuthTime time.Time

	// AccessToken is the access token issued alongside this ID token. When set,
	// the at_hash claim is derived from it (OIDC Core §3.1.3.6) so the RP can
	// verify the two were issued together and reject an access token swapped in
	// from a different response.
	AccessToken string

	// SessionID is the browser session this token was minted from; when set it
	// becomes the `sid` claim.
	//
	// sid is what makes logout targetable. GenerateLogoutToken already stamps sid
	// on every back-channel logout token, and a client may register
	// backchannel_logout_session_required — but the ID token carried no sid, so a
	// relying party had nothing to correlate that logout token against and could
	// only end all of the subject's sessions or none. OIDC Back-Channel Logout 1.0
	// §2.1 makes sid REQUIRED in the ID Token for exactly that reason, and the
	// discovery document already advertises it in claims_supported.
	SessionID string

	// Clock stamps iat/exp (and auth_time when AuthTime is zero). Nil is the
	// wall clock.
	Clock clock.Clock
}

// computeAtHash derives the at_hash claim from an access token: the base64url
// encoding of the left-most half of the hash of the token's ASCII octets, using
// the hash algorithm of the ID token's signature (OIDC Core §3.1.3.6).
//
// Both signing algorithms this key store supports — RS256 and PS256 — are
// SHA-256, so the left-most 128 bits are always what is encoded.
func computeAtHash(accessToken string) string {
	sum := sha256.Sum256([]byte(accessToken))
	return base64.RawURLEncoding.EncodeToString(sum[:len(sum)/2])
}

// buildAllowedClaimsSet returns the set of profile claim names that should be
// included based on the requested scopes and the client's mapping config.
// Returns nil when all claims should be included (params == nil).
func buildAllowedClaimsSet(params *IDTokenParams) map[string]struct{} {
	if params == nil || len(params.RequestedScopes) == 0 {
		return nil // include everything
	}
	mapping := defaultScopeClaimMap
	if params.ScopeClaimMappings != nil {
		mapping = params.ScopeClaimMappings
	}
	allowed := make(map[string]struct{})
	for _, scope := range params.RequestedScopes {
		for _, claim := range mapping[scope] {
			allowed[claim] = struct{}{}
		}
	}
	return allowed
}

// GenerateIDToken is the public entry point for ID token generation.
// It is assigned to the private implementation so tests can swap it out.
var GenerateIDToken = generateIDToken

func generateIDToken(userUUID, issuer, clientID, providerID string, profile *UserProfile, nonce string, params *IDTokenParams) (string, error) {
	return generateIDTokenWithContext(context.Background(), userUUID, issuer, clientID, providerID, profile, nonce, params)
}

// GenerateIDTokenWithContext issues an ID token using the caller context for
// tracing while preserving the swappable GenerateIDToken test hook.
func GenerateIDTokenWithContext(ctx context.Context, userUUID, issuer, clientID, providerID string, profile *UserProfile, nonce string, params *IDTokenParams) (string, error) {
	return generateIDTokenWithContext(ctx, userUUID, issuer, clientID, providerID, profile, nonce, params)
}

func generateIDTokenWithContext(ctx context.Context, userUUID, issuer, clientID, providerID string, profile *UserProfile, nonce string, params *IDTokenParams) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, span := otel.Tracer("jwt").Start(ctx, "jwt.generate_id_token")
	defer span.End()
	span.SetAttributes(
		attribute.String("user_uuid", userUUID),
		attribute.String("issuer", issuer),
		attribute.String("client_id", clientID),
	)
	// Input validation (SOC2 CC6.1 - Logical Access Controls)
	if strings.TrimSpace(userUUID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("userUUID cannot be empty")
	}
	if strings.TrimSpace(issuer) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("issuer cannot be empty")
	}
	if strings.TrimSpace(clientID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("clientID cannot be empty")
	}
	if strings.TrimSpace(providerID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("providerID cannot be empty")
	}

	// Generate secure JTI
	jti := generateSecureJTI()

	var clk clock.Clock
	if params != nil {
		clk = params.Clock
	}
	now := clock.Now(clk)
	// auth_time is the authentication event, not this issuance. See
	// IDTokenParams.AuthTime — falling back to now is only correct when the token
	// IS the product of a fresh authentication.
	authTime := now
	if params != nil && !params.AuthTime.IsZero() {
		authTime = params.AuthTime
	}
	claims := jwtlib.MapClaims{
		// Standard OIDC claims (OpenID Connect Core 1.0)
		"sub":        userUUID,
		"aud":        clientID,
		"iss":        issuer,
		"iat":        jwtlib.NewNumericDate(now),
		"exp":        jwtlib.NewNumericDate(now.Add(IDTokenTTL)),
		"nbf":        jwtlib.NewNumericDate(now),
		"jti":        jti,
		"auth_time":  jwtlib.NewNumericDate(authTime),
		"token_type": "id_token",

		// Auth client identification claims
		"client_id":   clientID,
		"provider_id": providerID,
	}
	// at_hash binds this ID token to the access token delivered with it
	// (OIDC Core §3.1.3.6).
	if params != nil && params.AccessToken != "" {
		claims["at_hash"] = computeAtHash(params.AccessToken)
	}
	// sid ties this token to the session, so a back-channel logout token — which
	// already carries sid — can be matched to the RP's local session.
	if params != nil && strings.TrimSpace(params.SessionID) != "" {
		claims["sid"] = params.SessionID
	}

	// Add nonce if provided (OIDC security requirement)
	if strings.TrimSpace(nonce) != "" {
		claims["nonce"] = nonce
	}

	// Build the set of allowed profile claims based on requested scopes.
	allowedClaims := buildAllowedClaimsSet(params)

	// addClaim adds a claim only when it passes the scope-filter.
	addClaim := func(name string, value any) {
		if allowedClaims == nil {
			claims[name] = value
			return
		}
		if _, ok := allowedClaims[name]; ok {
			claims[name] = value
		}
	}

	// Add profile claims filtered by the requested scopes.
	for name, value := range profile.Claims() {
		addClaim(name, value)
	}

	// Merge extra claims last (they may override profile claims). Client-configured
	// mappers were already stripped of reserved names at the read boundary.
	if params != nil {
		for k, v := range params.ExtraClaims {
			claims[k] = v
		}
		// Authentication context claims (OIDC Core §2 + RFC 8176).
		if len(params.AMR) > 0 {
			claims["amr"] = params.AMR
		}
		if params.ACR != "" {
			claims["acr"] = params.ACR
		}
	}

	alg := ""
	if params != nil {
		alg = params.SigningAlgorithm
	}
	tok, err := generateTokenWithAlgorithm(claims, alg, "")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "generate id token failed")
		return "", err
	}
	span.SetStatus(codes.Ok, "")
	return tok, nil
}

// GenerateRefreshToken is the public entry point for refresh token generation.
// It is assigned to the private implementation so tests can swap it out.
var GenerateRefreshToken = generateRefreshToken

func generateRefreshToken(userUUID, issuer, clientID, providerID string) (string, error) {
	return generateRefreshTokenWithContext(context.Background(), userUUID, issuer, clientID, providerID)
}

// GenerateRefreshTokenWithContext issues a refresh token using the caller
// context for tracing while preserving the swappable GenerateRefreshToken hook.
func GenerateRefreshTokenWithContext(ctx context.Context, userUUID, issuer, clientID, providerID string) (string, error) {
	return GenerateRefreshTokenWithOptionsContext(ctx, userUUID, issuer, clientID, providerID, nil)
}

func generateRefreshTokenWithContext(ctx context.Context, userUUID, issuer, clientID, providerID string) (string, error) {
	return GenerateRefreshTokenWithOptionsContext(ctx, userUUID, issuer, clientID, providerID, nil)
}

// GenerateRefreshTokenWithOptionsContext issues a refresh token using the caller
// context and optional per-issuance lifetime overrides.
func GenerateRefreshTokenWithOptionsContext(ctx context.Context, userUUID, issuer, clientID, providerID string, opts *RefreshTokenOptions) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, span := otel.Tracer("jwt").Start(ctx, "jwt.generate_refresh_token")
	defer span.End()
	span.SetAttributes(
		attribute.String("user_uuid", userUUID),
		attribute.String("issuer", issuer),
		attribute.String("client_id", clientID),
	)
	// Input validation (SOC2 CC6.1 - Logical Access Controls)
	if strings.TrimSpace(userUUID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("userUUID cannot be empty")
	}
	if strings.TrimSpace(issuer) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("issuer cannot be empty")
	}
	if strings.TrimSpace(clientID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("clientID cannot be empty")
	}
	if strings.TrimSpace(providerID) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return "", errors.New("providerID cannot be empty")
	}

	// Generate secure JTI
	jti := generateSecureJTI()

	var clk clock.Clock
	if opts != nil {
		clk = opts.Clock
	}
	now := clock.Now(clk)
	ttl := RefreshTokenTTL
	if opts != nil && opts.RefreshTokenTTL > 0 {
		ttl = opts.RefreshTokenTTL
	}
	claims := jwtlib.MapClaims{
		// Standard JWT claims
		"sub":        userUUID,
		"aud":        clientID,
		"iss":        issuer,
		"iat":        jwtlib.NewNumericDate(now),
		"exp":        jwtlib.NewNumericDate(now.Add(ttl)),
		"nbf":        jwtlib.NewNumericDate(now),
		"jti":        jti, // Secure unique identifier
		"token_type": "refresh_token",

		// Auth client identification claims
		"client_id":   clientID,
		"provider_id": providerID,
	}
	if opts != nil && strings.TrimSpace(opts.FamilyID) != "" {
		claims["rfid"] = strings.TrimSpace(opts.FamilyID)
	} else {
		claims["rfid"] = generateSecureJTI()
	}
	if opts != nil && len(opts.AMR) > 0 {
		claims["amr"] = opts.AMR
	}
	if opts != nil && opts.ACR != "" {
		claims["acr"] = opts.ACR
	}
	if opts != nil && strings.TrimSpace(opts.SessionID) != "" {
		claims["sid"] = strings.TrimSpace(opts.SessionID)
	}
	if opts != nil && !opts.AuthTime.IsZero() {
		claims["auth_time"] = jwtlib.NewNumericDate(opts.AuthTime)
	}

	alg := ""
	if opts != nil {
		alg = opts.SigningAlgorithm
	}
	tok, err := generateTokenWithAlgorithm(claims, alg, "")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "generate refresh token failed")
		return "", err
	}
	span.SetStatus(codes.Ok, "")
	return tok, nil
}

// generateToken creates a JWT with enhanced security validation
// Complies with SOC2 CC6.1 and ISO27001 A.10.1.1
func generateToken(claims jwtlib.MapClaims) (string, error) {
	return generateTokenWithAlgorithm(claims, "RS256", "")
}

// generateTokenWithAlgorithm signs claims; typ overrides the default "JWT" header.
func generateTokenWithAlgorithm(claims jwtlib.MapClaims, alg, typ string) (string, error) {
	priv, kid := defaultKeyStore.signingKey()
	if priv == nil {
		return "", errors.New("private key not initialized - call InitJWTKeys() first")
	}

	// Validate required claims are present
	requiredClaims := []string{"sub", "aud", "iss", "iat", "exp", "jti"}
	for _, claim := range requiredClaims {
		if _, exists := claims[claim]; !exists {
			return "", fmt.Errorf("required claim '%s' is missing", claim)
		}
	}

	var method jwtlib.SigningMethod
	switch strings.ToUpper(strings.TrimSpace(alg)) {
	case "", "RS256":
		method = jwtlib.SigningMethodRS256
	case "PS256":
		method = jwtlib.SigningMethodPS256
	case "ES256":
		return "", errors.New("ES256 signing requires an ECDSA key store")
	default:
		return "", fmt.Errorf("unsupported signing algorithm: %s", alg)
	}

	token := jwtlib.NewWithClaims(method, claims)
	token.Header["kid"] = kid
	if typ != "" {
		token.Header["typ"] = typ
	}

	return token.SignedString(priv)
}

// ValidateToken performs comprehensive JWT validation
// Complies with SOC2 CC6.1, CC6.3 and ISO27001 A.9.4.2
// ──────────────────────────────────────────────────────────────────────────────
// Step-up challenge tokens (short-lived, MFA re-auth)
// ──────────────────────────────────────────────────────────────────────────────

// Challenge token purposes. A login challenge finishes an in-flight login and
// mints a brand-new session; a step-up challenge only elevates the session the
// caller already holds. They must never be redeemable at each other's endpoint,
// or any signed-in user could turn their own step-up challenge into a login for
// a client (and tenant) they never authenticated to.
const (
	ChallengePurposeLoginMFA = "login_mfa"
	ChallengePurposeStepUp   = "step_up"
)

// GenerateStepUpChallengeToken issues a short-lived signed JWT used as a
// step-up challenge handle. The token encodes the user's UUID and optional
// allowed MFA methods so the verifier can cross-check the completed factor.
func GenerateStepUpChallengeToken(userUUID string, ttl time.Duration, allowedMethods ...[]string) (string, error) {
	return GenerateStepUpChallengeTokenWithContext(context.Background(), userUUID, ttl, allowedMethods...)
}

// GenerateStepUpChallengeTokenWithContext issues a short-lived step-up
// challenge token (purpose step_up) using the caller context for tracing.
func GenerateStepUpChallengeTokenWithContext(ctx context.Context, userUUID string, ttl time.Duration, allowedMethods ...[]string) (string, error) {
	var methods []string
	if len(allowedMethods) > 0 {
		methods = allowedMethods[0]
	}
	return generateChallengeTokenWithContext(ctx, userUUID, ttl, ChallengePurposeStepUp, "", "", methods, nil)
}

// GenerateLoginMFAChallengeTokenWithContext issues the login second-step
// challenge (purpose login_mfa), bound to the client the first factor was
// proven against. primaryAMR records the first factor (empty for password) so
// the completed session's amr reflects passwordless logins accurately.
func GenerateLoginMFAChallengeTokenWithContext(ctx context.Context, userUUID, clientUUID string, ttl time.Duration, primaryAMR string, allowedMethods []string) (string, error) {
	return generateChallengeTokenWithContext(ctx, userUUID, ttl, ChallengePurposeLoginMFA, clientUUID, primaryAMR, allowedMethods, nil)
}

// GenerateLoginMFAChallengeTokenWithClaims is GenerateLoginMFAChallengeTokenWithContext
// with extra claims the completed login needs (the federated upstream session,
// OAU-006). An extra claim never replaces one the challenge sets itself.
func GenerateLoginMFAChallengeTokenWithClaims(ctx context.Context, userUUID, clientUUID string, ttl time.Duration, primaryAMR string, allowedMethods []string, extra map[string]any) (string, error) {
	return generateChallengeTokenWithContext(ctx, userUUID, ttl, ChallengePurposeLoginMFA, clientUUID, primaryAMR, allowedMethods, extra)
}

func generateChallengeTokenWithContext(ctx context.Context, userUUID string, ttl time.Duration, purpose, clientUUID, primaryAMR string, allowedMethods []string, extra map[string]any) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_, span := otel.Tracer("jwt").Start(ctx, "jwt.generate_step_up_challenge_token")
	defer span.End()

	jti := generateSecureJTI()
	now := time.Now()
	issuer := TokenIssuer("")
	claims := jwtlib.MapClaims{
		"sub":     userUUID,
		"aud":     issuer,
		"iss":     issuer,
		"jti":     jti,
		"typ":     "step_up_challenge",
		"purpose": purpose,
		"iat":     jwtlib.NewNumericDate(now),
		"exp":     jwtlib.NewNumericDate(now.Add(ttl)),
	}
	if clientUUID != "" {
		claims["client_id"] = clientUUID
	}
	if len(allowedMethods) > 0 {
		claims["allowed_methods"] = allowedMethods
	}
	if primaryAMR != "" {
		claims["primary_amr"] = primaryAMR
	}
	for k, v := range extra {
		if _, taken := claims[k]; !taken {
			claims[k] = v
		}
	}
	tok, err := generateToken(claims)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "generate step-up challenge token failed")
		return "", fmt.Errorf("step-up challenge token: %w", err)
	}
	span.SetStatus(codes.Ok, "")
	return tok, nil
}

// ValidateStepUpChallengeToken validates a step-up (session elevation)
// challenge token and returns its claims. Returns an error when expired, wrong
// type or purpose, or signature invalid.
func ValidateStepUpChallengeToken(ctx context.Context, tokenString string) (jwtlib.MapClaims, error) {
	return validateChallengeToken(ctx, tokenString, ChallengePurposeStepUp)
}

// ValidateLoginMFAChallengeToken validates a login second-step challenge token
// and returns its claims. A step-up challenge is rejected on its purpose.
func ValidateLoginMFAChallengeToken(ctx context.Context, tokenString string) (jwtlib.MapClaims, error) {
	return validateChallengeToken(ctx, tokenString, ChallengePurposeLoginMFA)
}

func validateChallengeToken(ctx context.Context, tokenString, purpose string) (jwtlib.MapClaims, error) {
	claims, err := ValidateTokenWithContext(ctx, tokenString)
	if err != nil {
		return nil, err
	}
	if typ, _ := claims["typ"].(string); typ != "step_up_challenge" {
		return nil, errors.New("token is not a step-up challenge token")
	}
	if got, _ := claims["purpose"].(string); got != purpose {
		return nil, errors.New("challenge token was issued for a different purpose")
	}
	return claims, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// acr / amr helpers
// ──────────────────────────────────────────────────────────────────────────────

// AMRValues contains the standard Authentication Methods References.
const (
	AMRPassword  = "pwd"
	AMROTP       = "otp"
	AMRMFA       = "mfa"
	AMRWebAuthn  = "webauthn"
	AMRSMS       = "sms"
	AMRMagicLink = "magic_link"
	AMRFederated = "federated"
)

// ACRLevel1 is the ACR value for single-factor authentication (password only).
const ACRLevel1 = "1"

// ACRLevel2 is the ACR value for multi-factor authentication.
const ACRLevel2 = "2"

func ValidateToken(tokenString string) (jwtlib.MapClaims, error) {
	return ValidateTokenWithContext(context.Background(), tokenString)
}

func ValidateTokenWithContext(ctx context.Context, tokenString string) (jwtlib.MapClaims, error) {
	return Validator{}.ValidateToken(ctx, tokenString)
}

// Validator validates this server's tokens against an injected clock. The
// zero value uses the wall clock; the package-level Validate* functions are
// that zero value.
type Validator struct {
	Clock clock.Clock
}

// ValidateToken is ValidateTokenWithContext with the validator's clock.
func (v Validator) ValidateToken(ctx context.Context, tokenString string) (jwtlib.MapClaims, error) {
	// Small fixed clock-skew tolerance. See tokenValidationLeeway for why this
	// is not a per-tenant value.
	// golang-jwt reads "exp":0 as not set; a token without a real expiry
	// must not validate forever.
	return validateToken(ctx, tokenString, jwtlib.WithLeeway(tokenValidationLeeway), jwtlib.WithExpirationRequired(), jwtlib.WithTimeFunc(v.now))
}

func (v Validator) now() time.Time { return clock.Now(v.Clock) }

// ValidateIDTokenHint validates an RP-Initiated Logout id_token_hint: signature,
// key, issuer and required claims as usual, but an expired token is accepted.
// The hint only names the session to end, and RPs routinely send the ID token
// of a session that has already timed out (RP-Initiated Logout 1.0 §2, OAU-007).
func ValidateIDTokenHint(ctx context.Context, tokenString string) (jwtlib.MapClaims, error) {
	return validateToken(ctx, tokenString, jwtlib.WithoutClaimsValidation())
}

func validateToken(ctx context.Context, tokenString string, parserOpts ...jwtlib.ParserOption) (jwtlib.MapClaims, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, span := otel.Tracer("jwt").Start(ctx, "jwt.validate_token")
	defer span.End()

	if !defaultKeyStore.hasPublicKey() {
		err := errors.New("public key not initialized - call InitJWTKeys() first")
		span.RecordError(err)
		span.SetStatus(codes.Error, "validate token failed")
		return nil, err
	}

	// Input validation
	if strings.TrimSpace(tokenString) == "" {
		span.SetStatus(codes.Error, "invalid input")
		return nil, errors.New("token cannot be empty")
	}

	parser := jwtlib.NewParser(parserOpts...)
	claims := jwtlib.MapClaims{}
	_, err := parser.ParseWithClaims(tokenString, claims, func(t *jwtlib.Token) (interface{}, error) {
		// Validate signing method (prevent algorithm confusion attacks)
		if method, ok := t.Method.(*jwtlib.SigningMethodRSA); ok {
			if method != jwtlib.SigningMethodRS256 {
				return nil, fmt.Errorf("unexpected RSA signing method: %v", method.Alg())
			}
		} else if method, ok := t.Method.(*jwtlib.SigningMethodRSAPSS); ok {
			if method != jwtlib.SigningMethodPS256 {
				return nil, fmt.Errorf("unexpected RSA-PSS signing method: %v", method.Alg())
			}
		} else {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}

		// Look up the public key by KID. This supports both the active key and
		// any recently retired keys (within RefreshTokenTTL) so tokens signed
		// before a rotation remain valid until they naturally expire.
		// Tokens without a KID header (pre-rotation or test-crafted) are
		// verified with the active key for backward compatibility.
		kidVal, _ := t.Header["kid"].(string)
		return verificationKeyWithRefresh(ctx, kidVal)
	})

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token parsing failed")
		return nil, fmt.Errorf("token parsing failed: %w", err)
	}

	// Additional security validations
	if err := validateTokenClaims(claims); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token claims validation failed")
		return nil, fmt.Errorf("token validation failed: %w", err)
	}

	// JTI denylist check — rejects explicitly revoked access tokens.
	if checker := getJTIChecker(); checker != nil {
		if jti, ok := claims["jti"].(string); ok && jti != "" {
			denied, checkErr := checker(ctx, jti)
			if checkErr != nil {
				span.RecordError(checkErr)
				span.SetStatus(codes.Error, "jti denylist check failed")
				return nil, fmt.Errorf("%w: %w", ErrRevocationUnknown, checkErr)
			}
			if denied {
				span.SetStatus(codes.Error, "token revoked")
				return nil, errors.New("token has been revoked")
			}
		}
	}

	span.SetStatus(codes.Ok, "")
	return claims, nil
}

// validateTokenClaims performs additional security validations on JWT claims
func validateTokenClaims(claims jwtlib.MapClaims) error {
	// Validate required claims exist
	requiredClaims := []string{"sub", "aud", "iss", "iat", "exp", "jti"}
	for _, claim := range requiredClaims {
		if _, exists := claims[claim]; !exists {
			return fmt.Errorf("required claim '%s' is missing", claim)
		}
	}

	// Validate subject is not empty
	if sub, ok := claims["sub"].(string); !ok || strings.TrimSpace(sub) == "" {
		return errors.New("subject (sub) claim is invalid or empty")
	}

	// Validate audience is not empty
	if aud, ok := claims["aud"].(string); !ok || strings.TrimSpace(aud) == "" {
		return errors.New("audience (aud) claim is invalid or empty")
	}

	// Validate the issuer is this server's (RFC 7519 §4.1.1). Tenant isolation
	// does not come from iss, which is one value for every tenant, but from the
	// client_id and tenant_id claims callers scope on.
	iss, ok := claims["iss"].(string)
	if !ok || strings.TrimSpace(iss) == "" {
		return errors.New("issuer (iss) claim is invalid or empty")
	}
	if err := validateIssuerClaim(strings.TrimSpace(iss)); err != nil {
		return err
	}

	// Validate JTI is not empty (prevents token reuse)
	if jti, ok := claims["jti"].(string); !ok || strings.TrimSpace(jti) == "" {
		return errors.New("JTI (jti) claim is invalid or empty")
	}

	// Additional time-based validations are handled by jwt library
	// but we could add custom business logic here

	return nil
}

// ParseTokenUnverified decodes a raw JWT string without any signature
// verification. It returns the parsed claims as a map and the token's
// signing algorithm. Used by multi-issuer middleware to peek at the
// issuer claim before deciding which validation path to take.
func ParseTokenUnverified(rawToken string) (map[string]interface{}, string, error) {
	parser := jwtlib.NewParser()
	token, _, err := parser.ParseUnverified(rawToken, jwtlib.MapClaims{})
	if err != nil {
		return nil, "", err
	}
	claims, ok := token.Claims.(jwtlib.MapClaims)
	if !ok {
		return nil, "", fmt.Errorf("invalid claims type")
	}
	alg := token.Method.Alg()
	result := make(map[string]interface{}, len(claims))
	for k, v := range claims {
		result[k] = v
	}
	return result, alg, nil
}

// ──────────────────────────────────────────────────────────────────────────────
// Back-Channel Logout tokens (OpenID Connect Back-Channel Logout 1.0 §2.4)
// ──────────────────────────────────────────────────────────────────────────────

// BackchannelLogoutEventURI is the event identifier a logout token MUST carry.
// Its presence is how a relying party distinguishes a logout token from an ID
// token, so it is not optional.
const BackchannelLogoutEventURI = "http://schemas.openid.net/event/backchannel-logout"

// logoutTokenTTL is deliberately short: the token is consumed immediately by the
// RP's back-channel endpoint and never held.
const logoutTokenTTL = 2 * time.Minute

// GenerateLogoutToken mints a logout token for one relying party.
//
// Per §2.4 the token carries `sub` and/or `sid` (we send both — `sid` is what
// lets an RP end exactly the right session rather than every session for the
// user), the `events` claim above, and a `jti` for replay detection. It MUST
// NOT contain a `nonce`; a validator that accepts one cannot tell a logout
// token from an ID token.
func GenerateLogoutToken(issuer, audience, subject, sessionID string) (string, error) {
	if issuer == "" || audience == "" {
		return "", errors.New("issuer and audience are required for a logout token")
	}
	if subject == "" && sessionID == "" {
		return "", errors.New("a logout token requires sub, sid, or both")
	}

	now := time.Now()
	claims := jwtlib.MapClaims{
		"iss": issuer,
		"aud": audience,
		"iat": jwtlib.NewNumericDate(now),
		"exp": jwtlib.NewNumericDate(now.Add(logoutTokenTTL)),
		"jti": generateSecureJTI(),
		"events": map[string]any{
			BackchannelLogoutEventURI: map[string]any{},
		},
	}
	if subject != "" {
		claims["sub"] = subject
	}
	if sessionID != "" {
		claims["sid"] = sessionID
	}

	// generateTokenWithAlgorithm requires `sub`; a sid-only logout token is legal
	// per spec, so sign it directly rather than through that helper.
	priv, kid := defaultKeyStore.signingKey()
	if priv == nil {
		return "", errors.New("private key not initialized - call InitJWTKeys() first")
	}
	token := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	// Back-Channel Logout §2.4 recommends explicit typing, so an RP can tell a
	// logout token from an ID or access token by its header (TOK-008).
	token.Header["typ"] = "logout+jwt"
	return token.SignedString(priv)
}
