package authn

import (
	"context"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenHelper_GenerateTokenSetWithAuthContext_Defaults(t *testing.T) {
	initTestJWTKeysService(t)
	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()

	accessToken, idToken, refreshToken, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{})

	require.NoError(t, err)
	assert.NotEmpty(t, accessToken)
	assert.NotEmpty(t, idToken)
	assert.NotEmpty(t, refreshToken)
}

func TestTokenHelper_GenerateTokenSetWithAuthContext_CustomContext(t *testing.T) {
	initTestJWTKeysService(t)
	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()

	accessToken, idToken, refreshToken, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{
		AMR:       []string{jwt.AMRPassword, jwt.AMROTP},
		ACR:       jwt.ACRLevel2,
		SessionID: "session-1",
	})

	require.NoError(t, err)
	assert.NotEmpty(t, accessToken)
	assert.NotEmpty(t, idToken)
	assert.NotEmpty(t, refreshToken)
}

// ARC-022: the access token a hosted login hands out, minted for real.
func TestTokenHelper_GenerateTokenSetWithAuthContext_MintedClaims(t *testing.T) {
	initTestJWTKeysService(t)
	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()
	client.Tenant = &Tenant{TenantID: 1, Name: "acme"}

	accessToken, _, _, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{SessionID: "session-1"})
	require.NoError(t, err)

	claims, err := jwt.ValidateAccessTokenWithContext(context.Background(), accessToken)
	require.NoError(t, err)
	assert.Equal(t, testTokenIssuer, claims["iss"])
	assert.Equal(t, "test-client", claims["aud"])
	assert.Equal(t, "test-client", claims["client_id"])
	assert.Equal(t, "sub-1", claims["sub"])
	assert.Equal(t, "acme", claims["provider_id"])
	assert.Equal(t, "session-1", claims["sid"])
	assert.Equal(t, DefaultTokenScope, claims["scope"])
	assert.Equal(t, jwt.ACRLevel1, claims["acr"])
}

func TestTokenHelper_GenerateTokenSetWithAuthContext_StampsTenantClaim(t *testing.T) {
	initTestJWTKeysService(t)
	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()
	client.TenantID = 42

	// The tenant_id claim VALUE is the tenant's opaque UUID (resolved from the PK
	// via the injected resolver), NOT the internal PK.
	tenantUUID := uuid.New()
	shared.SetTenantRefResolver(staticTenantRef{id: 42, id2uuid: tenantUUID})
	t.Cleanup(func() { shared.SetTenantRefResolver(nil) })

	// Stamped on every token, whether or not the tenant's policy lists the claim
	// (ARC-022): every flow carries tenant_id by one rule.
	for name, extra := range map[string]map[string]any{
		"policy lists tenant_id": {"roles": nil},
		"policy omits it":        nil,
	} {
		t.Run(name, func(t *testing.T) {
			accessToken, _, _, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{
				ExtraAccessClaims: extra,
			})
			require.NoError(t, err)

			claims, err := jwt.ValidateToken(accessToken)
			require.NoError(t, err)
			assert.Equal(t, tenantUUID.String(), claims["tenant_id"], "tenant_id claim must carry the opaque UUID, not the PK")
		})
	}
}

// staticTenantRef is a test double for shared.TenantRefResolver mapping one
// tenant's internal id to its uuid.
type staticTenantRef struct {
	id      int64
	id2uuid uuid.UUID
}

func (s staticTenantRef) TenantUUIDByID(_ context.Context, id int64) (uuid.UUID, bool) {
	if id == s.id {
		return s.id2uuid, true
	}
	return uuid.Nil, false
}

func (s staticTenantRef) TenantIDByUUID(_ context.Context, u uuid.UUID) (int64, bool) {
	if u == s.id2uuid {
		return s.id, true
	}
	return 0, false
}

func TestTokenHelper_ResponseBuilders(t *testing.T) {
	issuedAt := time.Now().Unix()
	login := buildLoginTokenResponse("access", "id", "refresh", issuedAt)
	register := buildRegisterTokenResponse("access", "id", "refresh", issuedAt)

	assert.Equal(t, "Bearer", login.TokenType)
	assert.Equal(t, issuedAt, login.IssuedAt)
	assert.Equal(t, "Bearer", register.TokenType)
	assert.Equal(t, issuedAt, register.IssuedAt)
}

// unverifiedClaims decodes a token's payload without checking the signature.
// These tests assert on what was STAMPED, so verification is beside the point.
func unverifiedClaims(t *testing.T, token string) jwtlib.MapClaims {
	t.Helper()
	claims := jwtlib.MapClaims{}
	_, _, err := jwtlib.NewParser().ParseUnverified(token, claims)
	require.NoError(t, err)
	return claims
}

// Every token in one set must name the SAME issuer, and that issuer is the
// authorization server (APP_PUBLIC_HOSTNAME), never the client's own domain.
//
// The access token was moved onto jwt.TokenIssuer but the ID and refresh tokens
// were left stamping *client.Domain, so one login returned a set whose members
// disagreed about who issued them. The ID token is the one a relying party runs
// the OIDC Core §3.1.3.7 step-2 issuer comparison against, so a compliant RP
// rejected every first-party login and registration token.
func TestTokenSetIssuerIsTheAuthorizationServerNotTheClientDomain(t *testing.T) {
	initTestJWTKeysService(t)

	const asIssuer = "https://as.example.test"
	prev := config.AppPublicHostname
	config.AppPublicHostname = asIssuer
	t.Cleanup(func() { config.AppPublicHostname = prev })

	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()
	require.NotNil(t, client.Domain)
	require.NotEqual(t, asIssuer, *client.Domain, "fixture must differ from the AS issuer or this proves nothing")

	access, id, refresh, err := generateTokenSetWithAuthContext(
		context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{SessionID: "session-abc"},
	)
	require.NoError(t, err)

	for name, token := range map[string]string{"access": access, "id": id, "refresh": refresh} {
		claims := unverifiedClaims(t, token)
		assert.Equal(t, asIssuer, claims["iss"], "%s token must carry the authorization server's issuer", name)
		assert.NotEqual(t, *client.Domain, claims["iss"], "%s token must not carry the client domain", name)
	}
}

// sid is what lets a relying party act on a back-channel logout token:
// GenerateLogoutToken stamps sid, so the ID token has to carry the same value
// for the RP to know WHICH of its sessions to end (OIDC Back-Channel Logout 1.0
// §2.1). The ID token previously carried no sid at all.
func TestIDTokenCarriesTheSessionID(t *testing.T) {
	initTestJWTKeysService(t)

	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()

	const sessionID = "9e4d11a8-1757-45f1-9493-4fd33ae069e3"
	access, id, _, err := generateTokenSetWithAuthContext(
		context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{SessionID: sessionID},
	)
	require.NoError(t, err)

	assert.Equal(t, sessionID, unverifiedClaims(t, id)["sid"], "ID token must carry sid")
	assert.Equal(t, sessionID, unverifiedClaims(t, access)["sid"], "access token must carry sid")
}

// A token set minted outside any session (no SessionID) must simply omit sid
// rather than stamping an empty one, which an RP would read as a real session.
func TestIDTokenOmitsSessionIDWhenThereIsNoSession(t *testing.T) {
	initTestJWTKeysService(t)

	user := buildActiveUser(t, "Password123!")
	client := buildActiveClient()

	_, id, _, err := generateTokenSetWithAuthContext(
		context.Background(), jwt.Minter{}, "sub-1", user, client, tokenAuthContext{},
	)
	require.NoError(t, err)

	_, present := unverifiedClaims(t, id)["sid"]
	assert.False(t, present, "ID token must omit sid when there is no session")
}
