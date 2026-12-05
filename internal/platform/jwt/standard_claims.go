package jwt

// claimKind is the JSON type OIDC Core §5.1 fixes for a standard claim.
type claimKind int

const (
	kindString claimKind = iota
	kindBool
	kindNumber
	kindObject
)

// standardClaimKinds lists the OIDC Core §5.1 standard claims and their types.
var standardClaimKinds = map[string]claimKind{
	"name": kindString, "given_name": kindString, "family_name": kindString,
	"middle_name": kindString, "nickname": kindString, "preferred_username": kindString,
	"profile": kindString, "picture": kindString, "website": kindString,
	"email": kindString, "gender": kindString, "birthdate": kindString,
	"zoneinfo": kindString, "locale": kindString, "phone_number": kindString,
	"email_verified": kindBool, "phone_number_verified": kindBool,
	"updated_at": kindNumber,
	"address":    kindObject,
}

// HasStandardClaimType reports whether value may be emitted under name: any
// value for a non-standard name, and only the §5.1 type for a standard one. A
// mapper writing "updated_at":"yesterday" or "email_verified":"yes" would hand
// relying parties a claim their OIDC library cannot parse.
func HasStandardClaimType(name string, value any) bool {
	kind, ok := standardClaimKinds[name]
	if !ok {
		return true
	}
	switch value.(type) {
	case string:
		return kind == kindString
	case bool:
		return kind == kindBool
	case float64, float32, int, int32, int64, uint, uint32, uint64:
		return kind == kindNumber
	case map[string]any:
		return kind == kindObject
	}
	return false
}

// ClaimsSupported is the discovery document's claims_supported: every claim an
// ID token or userinfo response from this server can carry. TestClaimsSupported
// pins it to what generateIDToken actually emits.
var ClaimsSupported = []string{
	// Protocol claims (RFC 7519, OIDC Core §2, Back-Channel Logout §2.1).
	"iss", "sub", "aud", "exp", "iat", "nbf", "jti", "auth_time", "nonce",
	"acr", "amr", "at_hash", "sid",
	// Issuer-stamped: the client and its provider, the token kind, and the
	// tenant and roles a token policy may add.
	"client_id", "provider_id", "token_type", "tenant_id", "roles",
	// OIDC Core §5.1 profile claims this server holds data for.
	"name", "given_name", "family_name", "middle_name", "preferred_username",
	"picture", "birthdate", "gender", "zoneinfo", "locale", "updated_at",
	"email", "email_verified", "phone_number", "phone_number_verified", "address",
}
