package authn

import (
	"context"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/crypto"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

const (
	DefaultAccessTokenExpiresIn = shared.DefaultAccessTokenExpiresIn
	DefaultTokenScope           = shared.DefaultTokenScope
)

func hashUserBearerToken(token string) string {
	return crypto.HashAuthorizationCode(strings.TrimSpace(token))
}

type tokenAuthContext struct {
	AMR       []string
	ACR       string
	SessionID string
	// AuthTime is when the user authenticated. Fresh logins set it to now;
	// refresh carries the original value so rotation never resets it.
	AuthTime               time.Time
	AccessTokenTTLSeconds  int
	RefreshTokenTTLSeconds int
	RefreshTokenFamilyID   string
	SigningAlgorithm       string
	ExtraAccessClaims      map[string]any
	// Roles reads the user's roles when the tenant's token policy asks for the
	// `roles` access claim. Nil omits the claim.
	Roles               userRoleReader
	CookieSecure        bool
	CookieHTTPOnly      bool
	CookieSameSite      string
	CookieRefreshMaxAge int
	HasCookiePolicy     bool
}

// userRoleReader is the slice of UserRepository the `roles` claim needs.
type userRoleReader interface {
	FindRoles(userID int64) ([]Role, error)
}

func passwordAuthContext() tokenAuthContext {
	return tokenAuthContext{
		AMR: []string{jwt.AMRPassword},
		ACR: jwt.ACRLevel1,
	}
}

func generateTokenSet(minter AccessTokenMinter, sub string, user *User, client *Client) (accessToken, idToken, refreshToken string, err error) {
	return generateTokenSetWithContext(context.Background(), minter, sub, user, client)
}

func generateTokenSetWithContext(ctx context.Context, minter AccessTokenMinter, sub string, user *User, client *Client) (accessToken, idToken, refreshToken string, err error) {
	return generateTokenSetWithAuthContext(ctx, minter, sub, user, client, passwordAuthContext())
}

var jwtGenIDToken = jwt.GenerateIDTokenWithContext
var jwtGenRefreshToken = jwt.GenerateRefreshTokenWithContext
var jwtGenRefreshTokenWithOptions = jwt.GenerateRefreshTokenWithOptionsContext

// authnTokenRealm maps this package's client projection onto jwt.TokenRealm, so
// a login token carries the same realm as an OAuth or federated one.
func authnTokenRealm(client *Client) string {
	if client == nil {
		return ""
	}
	name := ""
	if client.Tenant != nil {
		name = client.Tenant.Name
	} else if client.IdentityProvider != nil && client.IdentityProvider.Tenant != nil {
		name = client.IdentityProvider.Tenant.Name
	}
	return jwt.TokenRealm(name, clientTenantID(client))
}

func generateTokenSetWithAuthContext(ctx context.Context, minter AccessTokenMinter, sub string, user *User, client *Client, authCtx tokenAuthContext) (accessToken, idToken, refreshToken string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(authCtx.AMR) == 0 {
		authCtx.AMR = []string{jwt.AMRPassword}
	}
	if authCtx.ACR == "" {
		authCtx.ACR = jwt.ACRLevel1
	}

	accessOpts := &jwt.AccessTokenOptions{
		AMR:              authCtx.AMR,
		ACR:              authCtx.ACR,
		SessionID:        authCtx.SessionID,
		SigningAlgorithm: authCtx.SigningAlgorithm,
		AuthTime:         authCtx.AuthTime,
	}
	if authCtx.AccessTokenTTLSeconds > 0 {
		accessOpts.AccessTokenTTL = time.Duration(authCtx.AccessTokenTTLSeconds) * time.Second
	}
	if len(authCtx.ExtraAccessClaims) > 0 {
		accessOpts.ExtraClaims = authCtx.ExtraAccessClaims
		// The policy layer requests the tenant_id claim with a placeholder
		// (tokenAuthContextWithPolicy has no client/tenant context). Stamp the
		// tenant's opaque UUID here — NEVER the internal PK (least-disclosure per
		// RFC 9068, consistent with the dual-key design). The JWT parse layer
		// resolves it back to the internal id. Mirrors the OAuth token path.
		if _, ok := accessOpts.ExtraClaims["tenant_id"]; ok {
			if s := shared.TenantUUIDStringByID(ctx, clientTenantID(client)); s != "" {
				accessOpts.ExtraClaims["tenant_id"] = s
			} else {
				delete(accessOpts.ExtraClaims, "tenant_id")
			}
		}
		// The policy layer requests `roles` with a placeholder too; stamp the
		// user's role names, as the OAuth path and the ID token do (TOK-022).
		if _, ok := accessOpts.ExtraClaims["roles"]; ok {
			delete(accessOpts.ExtraClaims, "roles")
			if authCtx.Roles != nil && user != nil {
				roles, rerr := authCtx.Roles.FindRoles(user.UserID)
				if rerr != nil {
					return "", "", "", rerr
				}
				if names := authnRoleNames(roles); len(names) > 0 {
					accessOpts.ExtraClaims["roles"] = names
				}
			}
		}
	}

	realm := authnTokenRealm(client)
	accessToken, err = minter.MintAccessToken(ctx, jwt.AccessTokenRequest{
		Subject:      sub,
		Scope:        DefaultTokenScope,
		ClientID:     *client.Identifier,
		ClientDomain: client.Domain,
		Realm:        realm,
		Options:      accessOpts,
	})
	if err != nil {
		return "", "", "", err
	}

	profile := buildAuthNUserProfile(user)

	params := &jwt.IDTokenParams{
		RequestedScopes: strings.Fields(DefaultTokenScope),
		AMR:             authCtx.AMR,
		ACR:             authCtx.ACR,
		// Honor the tenant's signing_algorithm here too. The access and refresh
		// tokens above already pass it; without this line the first-party ID
		// token was always RS256, so a tenant on PS256 got an inconsistently
		// signed token set.
		SigningAlgorithm: authCtx.SigningAlgorithm,
		// Same session the access and refresh tokens are bound to, so a
		// back-channel logout token's sid resolves to a session the RP holds.
		SessionID: authCtx.SessionID,
		AuthTime:  authCtx.AuthTime,
	}

	// The ID token is the one a relying party actually validates `iss` on (OIDC
	// Core §3.1.3.7 step 2), so it must carry the AUTHORIZATION SERVER's issuer
	// exactly as discovery advertises it — same as the access token above. This
	// passed the raw client domain while the access token had already moved to
	// jwt.TokenIssuer, so a single login handed out a token set whose access and
	// ID tokens disagreed about who issued them, and every compliant RP rejected
	// the ID token.
	idToken, err = jwtGenIDToken(ctx, sub, jwt.TokenIssuerPtr(client.Domain), *client.Identifier, realm, profile, "", params)
	if err != nil {
		return "", "", "", err
	}

	rtOpts := &jwt.RefreshTokenOptions{
		FamilyID: authCtx.RefreshTokenFamilyID,
		AMR:      authCtx.AMR,
		ACR:      authCtx.ACR,
		// Bind the refresh token to this session, so revoking the session
		// revokes the refresh token with it.
		SessionID:        authCtx.SessionID,
		SigningAlgorithm: authCtx.SigningAlgorithm,
		AuthTime:         authCtx.AuthTime,
	}
	// Same issuer rule as the access and ID tokens: the refresh token is re-parsed
	// by this server on every rotation, and validateIssuerClaim matches `iss`
	// against the allowlist. Minting it under the client domain while the rest of
	// the set carries the authorization server's issuer left one token in the set
	// depending on the legacy client-domain entries staying in that allowlist.
	rtIssuer := jwt.TokenIssuerPtr(client.Domain)
	if authCtx.RefreshTokenTTLSeconds > 0 {
		rtOpts.RefreshTokenTTL = time.Duration(authCtx.RefreshTokenTTLSeconds) * time.Second
		refreshToken, err = jwtGenRefreshTokenWithOptions(ctx, sub, rtIssuer, *client.Identifier, realm, rtOpts)
	} else if authCtx.RefreshTokenFamilyID != "" {
		refreshToken, err = jwtGenRefreshTokenWithOptions(ctx, sub, rtIssuer, *client.Identifier, realm, rtOpts)
	} else {
		refreshToken, err = jwtGenRefreshToken(ctx, sub, rtIssuer, *client.Identifier, realm)
	}
	if err != nil {
		return "", "", "", err
	}

	return accessToken, idToken, refreshToken, nil
}

func buildAuthNUserProfile(user *User) *jwt.UserProfile {
	return &jwt.UserProfile{
		Name:          user.Fullname,
		Email:         user.Email,
		EmailVerified: user.IsEmailVerified,
		Phone:         user.Phone,
		PhoneVerified: user.IsPhoneVerified,
	}
}

func buildLoginTokenResponse(accessToken, idToken, refreshToken string, issuedAt int64) *LoginResponseDTO {
	return &LoginResponseDTO{
		AccessToken:  accessToken,
		IDToken:      idToken,
		RefreshToken: refreshToken,
		ExpiresIn:    DefaultAccessTokenExpiresIn,
		TokenType:    "Bearer",
		IssuedAt:     issuedAt,
	}
}

func applyLoginCookiePolicy(resp *LoginResponseDTO, policy secpolicy.EffectiveSessionPolicy) {
	if resp == nil {
		return
	}
	resp.CookieSecure = &policy.CookieSecure
	resp.CookieHTTPOnly = &policy.CookieHTTPOnly
	resp.CookieSameSite = policy.CookieSameSite
	if policy.RefreshTokenTTLSeconds > 0 {
		resp.RefreshTokenMaxAge = policy.RefreshTokenTTLSeconds
	}
	if policy.IdleTimeoutSeconds > 0 {
		resp.AccessTokenCookieMaxAge = int64(policy.IdleTimeoutSeconds)
	}
}

func applyRegisterCookiePolicy(resp *RegisterResponseDTO, policy secpolicy.EffectiveSessionPolicy) {
	if resp == nil {
		return
	}
	resp.CookieSecure = &policy.CookieSecure
	resp.CookieHTTPOnly = &policy.CookieHTTPOnly
	resp.CookieSameSite = policy.CookieSameSite
	if policy.RefreshTokenTTLSeconds > 0 {
		resp.RefreshTokenMaxAge = policy.RefreshTokenTTLSeconds
	}
	if policy.IdleTimeoutSeconds > 0 {
		resp.AccessTokenCookieMaxAge = int64(policy.IdleTimeoutSeconds)
	}
}

func buildRegisterTokenResponse(accessToken, idToken, refreshToken string, issuedAt int64) *RegisterResponseDTO {
	return &RegisterResponseDTO{
		AccessToken:  accessToken,
		IDToken:      idToken,
		RefreshToken: refreshToken,
		ExpiresIn:    DefaultAccessTokenExpiresIn,
		TokenType:    "Bearer",
		IssuedAt:     issuedAt,
	}
}

func authnRoleNames(roles []Role) []string {
	names := make([]string, 0, len(roles))
	for _, r := range roles {
		names = append(names, r.Name)
	}
	return names
}
