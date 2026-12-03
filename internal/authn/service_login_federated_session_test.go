package authn

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type attrsCapturingSessionService struct {
	mockSessionService
	attrs *SessionAttributes
}

func (m *attrsCapturingSessionService) CreateSessionWithPolicy(_ context.Context, _ int64, _ int64, _, _ string, _ secpolicy.EffectiveSessionPolicy, attrs SessionAttributes) (*UserSession, error) {
	m.attrs = &attrs
	return &UserSession{UserSessionUUID: uuid.New()}, nil
}

// OAU-006: the acr-2 session created after a federated sign-in's MFA step
// records the identity provider and its upstream sid, so the provider's
// back-channel logout finds and ends it like any federated session.
func TestCompleteMFALogin_FederatedSessionRecordsUpstream(t *testing.T) {
	initTestJWTKeysService(t)
	userUUID := uuid.New()
	user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Username: "fed-user", Status: shared.StatusActive, CreatedAt: time.Now()}
	client := buildActiveClient()
	clientID := "test-client"
	sessions := &attrsCapturingSessionService{}
	svc := &loginService{
		minter: platformjwt.Minter{},
		userRepo: &mockUserRepo{
			findByUUIDFn: func(any, ...string) (*User, error) { return user, nil },
			findByIDFn:   func(any, ...string) (*User, error) { return user, nil },
		},
		clientRepo: &mockClientRepo{
			findByIdentifierFn:      func(string) (*Client, error) { return client, nil },
			findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return client, nil },
		},
		userIdentityRepo: &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "fed-sub"}, nil
		}},
		securitySettingRepo: &mockSecuritySettingRepo{findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
			return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON(`{"mode":"optional"}`)}, nil
		}},
		sessionService:   sessions,
		authEventService: &mockAuthEventService{},
		mfaAuthenticator: &mockMFAAuthenticator{
			enrolledFn: func(int64) ([]string, error) { return []string{"totp"}, nil },
			verifyFactorFn: func(int64, string, string, []byte) ([]string, error) {
				return []string{platformjwt.AMRPassword, platformjwt.AMROTP}, nil
			},
		},
	}

	challenge, err := svc.FederatedMFAChallenge(context.Background(), user.UserID, client.ClientUUID, client.TenantID, 7, "upstream-sid")
	require.NoError(t, err)
	require.NotNil(t, challenge.MFAChallengeToken)

	_, err = svc.CompleteMFALogin(context.Background(), *challenge.MFAChallengeToken, "totp", "123456", nil, &clientID, nil)
	require.NoError(t, err)
	require.NotNil(t, sessions.attrs)
	require.NotNil(t, sessions.attrs.IdentityProviderID)
	assert.Equal(t, int64(7), *sessions.attrs.IdentityProviderID)
	require.NotNil(t, sessions.attrs.IDPSessionID)
	assert.Equal(t, "upstream-sid", *sessions.attrs.IDPSessionID)
	assert.Equal(t, platformjwt.ACRLevel2, sessions.attrs.ACR)

	t.Run("a non-federated challenge cannot name a provider", func(t *testing.T) {
		tok, err := platformjwt.GenerateLoginMFAChallengeTokenWithClaims(context.Background(), userUUID.String(), client.ClientUUID.String(), time.Minute, platformjwt.AMRMagicLink, []string{"totp"}, map[string]any{"idp_id": 7, "idp_sid": "x"})
		require.NoError(t, err)
		sessions.attrs = nil
		_, err = svc.CompleteMFALogin(context.Background(), tok, "totp", "123456", nil, &clientID, nil)
		require.NoError(t, err)
		require.NotNil(t, sessions.attrs)
		assert.Nil(t, sessions.attrs.IDPSessionID)
	})
}
