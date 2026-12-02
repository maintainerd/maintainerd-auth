package idp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type mockTokenAudienceResolver struct {
	resolveFn func(tenantID, clientID int64, audience, resource string) (string, error)
	permsFn   func(ctx context.Context, userID, tenantID int64, apiAudience string) ([]string, error)
}

func (m *mockTokenAudienceResolver) ResolveAudience(tenantID, clientID int64, audience, resource string) (string, error) {
	if m.resolveFn != nil {
		return m.resolveFn(tenantID, clientID, audience, resource)
	}
	return "", nil
}

func (m *mockTokenAudienceResolver) PermissionNames(ctx context.Context, userID, tenantID int64, apiAudience string) ([]string, error) {
	if m.permsFn != nil {
		return m.permsFn(ctx, userID, tenantID, apiAudience)
	}
	return nil, nil
}

// mintedFederationTokens records what generateTokens handed the JWT layer.
type mintedFederationTokens struct {
	sub, aud string
	access   *jwt.AccessTokenOptions
	id       *jwt.IDTokenParams
}

func captureFederationTokens(t *testing.T) *mintedFederationTokens {
	t.Helper()
	stubFederationTokenHooks(t)
	got := &mintedFederationTokens{}
	testMinter.mintFn = func(_ context.Context, req jwt.AccessTokenRequest) (string, error) {
		// The aud the minter stamps: the verified API audience, else the client.
		got.sub, got.aud, got.access = req.Subject, req.Audience, req.Options
		if got.aud == "" {
			got.aud = req.ClientID
		}
		return "access-token", nil
	}
	idpGenerateIDTokenWithContext = func(_ context.Context, _, _, _, _ string, _ *jwt.UserProfile, _ string, p *jwt.IDTokenParams) (string, error) {
		got.id = p
		return "id-token", nil
	}
	return got
}

// IDP-012: federation tokens follow the OAuth token endpoint's audience rule
// (the requested API if verified, else the client) and carry the same
// permissions claim, and never claim MFA the upstream login did not prove.
func TestFederationService_GenerateTokens_AudienceAndPermissions(t *testing.T) {
	user := &User{UserID: 7, UserUUID: uuid.New()}

	t.Run("no audience requested: aud is the client, no permissions, amr is not mfa", func(t *testing.T) {
		got := captureFederationTokens(t)
		svc := &federationService{minter: testMinter, userIdentityRepo: &mockFederationUserIdentityRepo{}, audienceResolver: &mockTokenAudienceResolver{
			permsFn: func(context.Context, int64, int64, string) ([]string, error) {
				t.Fatal("permissions must not be looked up without an API audience")
				return nil, nil
			},
		}}
		_, err := svc.generateTokens(context.Background(), user, federationClient(), "", "")
		require.NoError(t, err)
		assert.Equal(t, "app", got.aud)
		assert.NotContains(t, got.access.ExtraClaims, "permissions")
		assert.NotContains(t, got.access.AMR, jwt.AMRMFA)
		assert.NotContains(t, got.id.AMR, jwt.AMRMFA)
		assert.Equal(t, jwt.ACRLevel1, got.access.ACR)
	})

	t.Run("requested API: aud is the API and its permissions are stamped", func(t *testing.T) {
		got := captureFederationTokens(t)
		svc := &federationService{minter: testMinter, userIdentityRepo: &mockFederationUserIdentityRepo{}, audienceResolver: &mockTokenAudienceResolver{
			resolveFn: func(tenantID, clientID int64, audience, resource string) (string, error) {
				assert.Equal(t, int64(1), tenantID)
				assert.Equal(t, int64(10), clientID)
				assert.Equal(t, "https://api.example.com", audience)
				return audience, nil
			},
			permsFn: func(_ context.Context, userID, tenantID int64, apiAudience string) ([]string, error) {
				assert.Equal(t, int64(7), userID)
				assert.Equal(t, int64(1), tenantID)
				assert.Equal(t, "https://api.example.com", apiAudience)
				return []string{"orders:read"}, nil
			},
		}}
		_, err := svc.generateTokens(context.Background(), user, federationClient(), "https://api.example.com", "")
		require.NoError(t, err)
		assert.Equal(t, "https://api.example.com", got.aud)
		assert.Equal(t, []string{"orders:read"}, got.access.ExtraClaims["permissions"])
	})

	t.Run("an audience the client may not request mints nothing", func(t *testing.T) {
		got := captureFederationTokens(t)
		svc := &federationService{minter: testMinter, userIdentityRepo: &mockFederationUserIdentityRepo{}, audienceResolver: &mockTokenAudienceResolver{
			resolveFn: func(int64, int64, string, string) (string, error) {
				return "", apperror.NewValidation("the requested audience is not an API this client may request a token for")
			},
		}}
		resp, err := svc.generateTokens(context.Background(), user, federationClient(), "", "https://other.example.com")
		var verr *apperror.ValidationError
		require.ErrorAs(t, err, &verr)
		assert.Nil(t, resp)
		assert.Empty(t, got.sub)
	})

	t.Run("an audience with no resolver wired is refused", func(t *testing.T) {
		svc := &federationService{minter: testMinter, userIdentityRepo: &mockFederationUserIdentityRepo{}}
		_, err := svc.generateTokens(context.Background(), user, federationClient(), "https://api.example.com", "")
		var verr *apperror.ValidationError
		require.ErrorAs(t, err, &verr)
	})

	t.Run("permission lookup failure mints nothing", func(t *testing.T) {
		captureFederationTokens(t)
		svc := &federationService{minter: testMinter, userIdentityRepo: &mockFederationUserIdentityRepo{}, audienceResolver: &mockTokenAudienceResolver{
			resolveFn: func(_, _ int64, audience, _ string) (string, error) { return audience, nil },
			permsFn: func(context.Context, int64, int64, string) ([]string, error) {
				return nil, errors.New("db down")
			},
		}}
		_, err := svc.generateTokens(context.Background(), user, federationClient(), "https://api.example.com", "")
		var ierr *apperror.InternalError
		require.ErrorAs(t, err, &ierr)
	})
}

// IDP-014: the oauth2-callback (and SAML, which shares generateTokens) used to
// mint the upstream provider's user id as `sub`. It must be the user's
// client-reachable identity — the sub every other login method yields.
func TestFederationService_ExchangeOAuth2Code_MintsClientReachableSub(t *testing.T) {
	stubOAuth2Userinfo(t, `{"id":"external-id","email":"user@example.com","email_verified":true}`)
	got := captureFederationTokens(t)
	gdb, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	idp := activeOIDCProvider("idp-1")
	setIDPConfigJSON(idp, datatypes.JSON(json.RawMessage(`{"issuer":"https://auth.example.com","client_id":"test-client","client_secret":"secret","allow_jit_provisioning":true}`)))
	svc := &federationService{
		minter: testMinter,
		db:     gdb,
		idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn:     func(string) (*IdentityProvider, error) { return idp, nil },
			findSystemByTenantIDFn: systemIDPStub,
		},
		userIdentityRepo: &mockFederationUserIdentityRepo{
			findByUserIDAndIDPIDFn: func(userID int64, idpID int64) (*UserIdentity, error) {
				if idpID == idp.IdentityProviderID {
					return &UserIdentity{UserID: userID, Provider: idp.Provider, Sub: "external-id"}, nil
				}
				return &UserIdentity{UserID: userID, Sub: "builtin-sub"}, nil
			},
			findByUserIDAndClientReachableFn: func(userID, clientID int64) (*UserIdentity, error) {
				assert.Equal(t, int64(10), clientID)
				return &UserIdentity{UserID: userID, Sub: "builtin-sub"}, nil
			},
		},
		userRepo: &mockUserRepo{
			createFn: func(user *User) (*User, error) {
				user.UserID = 12
				user.UserUUID = uuid.New()
				return user, nil
			},
		},
		roleRepo: &mockRoleRepo{},
		clientRepo: &mockClientRepo{
			findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) {
				return federationClient(), nil
			},
		},
	}

	_, err := svc.ExchangeOAuth2Code(context.Background(), FederationOAuth2CallbackDTO{
		ProviderIdentifier: "idp-1", Code: "c", RedirectURI: "https://example.com", ClientID: "app",
	})
	require.NoError(t, err)
	assert.Equal(t, "builtin-sub", got.sub)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ARC-022: a federated login's realm is the tenant name, else "tenant:<id>",
// the same as an OAuth token's.
func TestFederationTokenRealm(t *testing.T) {
	assert.Equal(t, "acme", federationTokenRealm(&Client{TenantID: 1, Tenant: &Tenant{Name: "acme"}}))
	assert.Equal(t, "tenant:1", federationTokenRealm(&Client{TenantID: 1}))
	assert.Equal(t, "", federationTokenRealm(nil))
}
