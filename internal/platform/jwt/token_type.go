package jwt

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

// Values of the `token_type` claim this server stamps at issuance. Every token
// minted here carries exactly one of them, which is what makes it possible to
// refuse a token at an endpoint it was never meant for.
const (
	TokenTypeAccess  = "access_token"
	TokenTypeDPoP    = "DPoP" // an access token additionally bound to a DPoP key (RFC 9449 §6.1)
	TokenTypeID      = "id_token"
	TokenTypeRefresh = "refresh_token"
)

// ErrWrongTokenType is returned when a token is structurally valid and correctly
// signed but is not of the type the calling endpoint accepts.
var ErrWrongTokenType = errors.New("token is not an access token")

// IsAccessTokenType reports whether a `token_type` claim value denotes an access
// token. DPoP-bound access tokens carry "DPoP" instead of "access_token"
// (RFC 9449 §6.1 replaces the type when a cnf.jkt is present), so both are
// access tokens for authorization purposes.
func IsAccessTokenType(tokenType string) bool {
	switch tokenType {
	case TokenTypeAccess, TokenTypeDPoP:
		return true
	}
	return false
}

// ValidateAccessToken validates a token AND requires it to be an access token.
func ValidateAccessToken(tokenString string) (jwtlib.MapClaims, error) {
	return ValidateAccessTokenWithContext(context.Background(), tokenString)
}

// ValidateAccessTokenWithContext is the entry point every request-authentication
// path must use. ValidateTokenWithContext deliberately does not check what KIND
// of token it was handed — the refresh, id_token_hint, logout-token and
// introspection paths all need to validate their own type — so on the
// authorization path the type check has to happen here.
//
// Without it an ID token authenticates as its subject. Every token this server
// issues is signed with the same key and an ID token carries the same `sub` and
// `client_id` that the user-context middleware resolves on, so signature +
// sub/aud/iss/iat/exp/jti alone cannot tell the two apart. ID tokens are handed
// to relying parties by design (that is their entire purpose), and an ID token
// carries no `sid`, so one replayed as a Bearer token would also outlive logout,
// session revocation and password change for its full lifetime.
//
// RFC 9068 §4 (JWT access tokens) and OIDC Core §2 draw exactly this line: an
// ID token is an authentication receipt for the client, never an authorization
// credential for a resource server.
func ValidateAccessTokenWithContext(ctx context.Context, tokenString string) (jwtlib.MapClaims, error) {
	claims, err := ValidateTokenWithContext(ctx, tokenString)
	if err != nil {
		return nil, err
	}
	tokenType, _ := claims["token_type"].(string)
	if !IsAccessTokenType(tokenType) {
		// The value is issuer-stamped and non-secret, so naming it aids debugging
		// without leaking anything. A token with no token_type at all (step-up
		// challenge handles, or anything minted outside the standard helpers) is
		// rejected by the same branch — an unlabelled token is not an access token.
		if tokenType == "" {
			return nil, ErrWrongTokenType
		}
		return nil, fmt.Errorf("%w (token_type=%q)", ErrWrongTokenType, tokenType)
	}
	// RFC 9068 §4: a resource server checks the JOSE typ, which every access
	// token minted here carries (TOK-008); the token_type claim alone is ours.
	if !isAccessTokenHeaderTyp(tokenString) {
		return nil, fmt.Errorf("%w (typ is not at+jwt)", ErrWrongTokenType)
	}
	return claims, nil
}

// isAccessTokenHeaderTyp reports whether the token's JOSE header typ is at+jwt
// (or its full media type), compared case-insensitively (RFC 7515 §4.1.9).
func isAccessTokenHeaderTyp(tokenString string) bool {
	segment, _, ok := strings.Cut(tokenString, ".")
	if !ok {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return false
	}
	var header struct {
		Typ string `json:"typ"`
	}
	if json.Unmarshal(raw, &header) != nil {
		return false
	}
	typ := strings.ToLower(header.Typ)
	return typ == "at+jwt" || typ == "application/at+jwt"
}

// ──────────────────────────────────────────────────────────────────────────────
// Issuer
// ──────────────────────────────────────────────────────────────────────────────

// IsSelfIssued reports whether iss is this authorization server's issuer,
// TokenIssuer: the normalized APP_PUBLIC_HOSTNAME every token carries.
//
// It is an exact match against that ONE value (RFC 7519 §4.1.1, OIDC Core
// §3.1.3.7). It used to be a set of every registered client's domain, kept per
// process: never pruned, extended only on the replica that saved a client, and
// able to hijack federation, since a client whose domain was an external IdP's
// issuer made that IdP's tokens look like ours. Tenant isolation never came
// from iss (one issuer serves every tenant): it comes from the token's
// client_id and tenant_id claims.
func IsSelfIssued(iss string) bool {
	self := TokenIssuer("")
	return self != "" && iss == self
}

// SetAcceptedIssuers and ResetAcceptedIssuers are no-ops kept only so tests
// in other packages that still call them compile.
//
// Deprecated: the only accepted issuer is TokenIssuer; set
// config.AppPublicHostname instead. Remove once no test calls them.
func SetAcceptedIssuers([]string) {}

// ResetAcceptedIssuers is a no-op; see SetAcceptedIssuers.
//
// Deprecated: see SetAcceptedIssuers.
func ResetAcceptedIssuers() {}

// validateIssuerClaim accepts only this server's issuer, and fails closed when
// none is configured.
func validateIssuerClaim(iss string) error {
	if !IsSelfIssued(iss) {
		return fmt.Errorf("issuer (iss) claim %q is not a recognized issuer", iss)
	}
	return nil
}
