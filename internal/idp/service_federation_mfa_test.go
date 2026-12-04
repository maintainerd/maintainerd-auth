package idp

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/authn"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// mfaModeSettings serves a tenant security setting with the given MFA mode.
type mfaModeSettings struct {
	secpolicy.SecuritySettingRepository
	mode string
}

func (m mfaModeSettings) FindByTenantID(context.Context, int64) (*secpolicy.SecuritySetting, error) {
	return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON(`{"mode":"` + m.mode + `"}`)}, nil
}

// recordingSessionService records whether any session was created.
type recordingSessionService struct {
	mockSessionService
	created bool
}

func (r *recordingSessionService) CreateSession(ctx context.Context, userID, tenantID int64, ip, ua string) (*authn.UserSession, error) {
	r.created = true
	return r.mockSessionService.CreateSession(ctx, userID, tenantID, ip, ua)
}

// OAU-006: federated sign-in mints an acr=1 session with no second factor, so a
// tenant that enforces MFA must not get one through it.
func TestFederationService_MFAEnforcedTenantRefusesFederatedLogin(t *testing.T) {
	assertMFARefusal := func(t *testing.T, err error) {
		t.Helper()
		var unauth *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauth)
		assert.Contains(t, err.Error(), "multi-factor")
	}

	t.Run("broker callback refuses before the upstream exchange", func(t *testing.T) {
		sessions := &mockSessionService{}
		svc := &federationService{
			idpRepo:             &mockIdentityProviderRepo{findByIDFn: func(any, ...string) (*IdentityProvider, error) { return activeOIDCProvider("idp-1"), nil }},
			securitySettingRepo: mfaModeSettings{mode: "enforced"},
			sessionService:      sessions,
		}
		resolved, err := svc.ResolveBrokerUser(context.Background(), 1, "code", "", "", "https://example.com/cb", 10, false)
		assertMFARefusal(t, err)
		assert.Nil(t, resolved)
	})

	t.Run("broker callback with the MFA step pending resolves the user without a session", func(t *testing.T) {
		stubOAuth2Userinfo(t, `{"id":"external-sub"}`)
		idp := activeOIDCProvider("idp-1")
		idp.Provider = shared.IDPProviderFacebook
		setIDPConfigJSON(idp, datatypes.JSON(`{"issuer":"https://auth.example.com","client_id":"test-client","client_secret":"secret","userinfo_endpoint":"https://auth.example.com/userinfo","token_endpoint":"https://auth.example.com/token"}`))
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		userUUID := uuid.New()
		sessions := &recordingSessionService{}
		svc := &federationService{
			samlStore:        newFakeSAMLStore(),
			db:               gdb,
			idpRepo:          &mockIdentityProviderRepo{findByIDFn: func(any, ...string) (*IdentityProvider, error) { return idp, nil }},
			userIdentityRepo: identityRows{{UserIdentityID: 1, TenantID: 1, UserID: 30, IdentityProviderID: 1, Provider: "facebook", Sub: "external-sub"}}.repo(),
			userRepo: &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: 30, UserUUID: userUUID, Status: "active"}, nil
			}},
			securitySettingRepo: mfaModeSettings{mode: "enforced"},
			sessionService:      sessions,
		}
		resolved, err := svc.ResolveBrokerUser(context.Background(), 1, "code", "", "", "https://example.com/cb", 10, true)
		require.NoError(t, err)
		assert.Equal(t, int64(30), resolved.UserID)
		assert.Empty(t, resolved.SessionID)
		assert.False(t, sessions.created, "the MFA step creates the session, not the federated leg")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("token-issuing paths (OAuth2 code, external token, SAML) mint nothing", func(t *testing.T) {
		svc := &federationService{securitySettingRepo: mfaModeSettings{mode: "enforced"}}
		resp, err := svc.generateTokens(context.Background(), &User{UserID: 1, UserUUID: uuid.New()}, federationClient(), "", "", true)
		assertMFARefusal(t, err)
		assert.Nil(t, resp)
	})

	t.Run("tenants without enforced MFA keep social login", func(t *testing.T) {
		for _, mode := range []string{"optional", "disabled"} {
			svc := &federationService{securitySettingRepo: mfaModeSettings{mode: mode}}
			assert.NoError(t, svc.refuseWhenMFAEnforced(context.Background(), 1), mode)
		}
		assert.NoError(t, (&federationService{}).refuseWhenMFAEnforced(context.Background(), 1), "no settings repo")
	})
}
