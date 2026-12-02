package oauth

import "github.com/google/uuid"

// OAuthTokenResult is the internal result produced by the token service and
// rendered to the wire by the token handler.
type OAuthTokenResult struct {
	AccessToken  string
	TokenType    string
	ExpiresIn    int64
	RefreshToken string
	IDToken      string
	Scope        string
	// RefreshFamilyID is the family of the refresh token minted here, if any,
	// so a replayed code can revoke exactly it (OAU-036).
	RefreshFamilyID uuid.UUID
}
