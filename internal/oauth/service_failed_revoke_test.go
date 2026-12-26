package oauth

import (
	"context"
	"errors"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authevent"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
)

type tallyAuthEvents struct {
	mockAuthEventService
	logged *int
}

func (c *tallyAuthEvents) Log(context.Context, authevent.AuthEventInput) { *c.logged++ }

// OAU-046: revoke and logout never answer "done" for something that failed.
func TestRevoke_FailureIsNotA200(t *testing.T) {
	stored := &OAuthRefreshToken{OAuthRefreshTokenID: 42, ClientID: 10, UserID: 1}
	for name, tc := range map[string]struct {
		findErr, revokeErr error
		want               string
	}{
		"the token could not be read":       {findErr: errors.New("db down"), want: "server_error"},
		"the token could not be revoked":    {revokeErr: errors.New("db down"), want: "server_error"},
		"another request revoked it first":  {revokeErr: apperror.NewConflict("refresh token already revoked")},
		"the token was revoked by this one": {},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock := newMockDB(t)
			expectClientLookup(mock, mockClientRows())
			svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
				&mockOAuthRefreshTokenRepo{
					findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
						if tc.findErr != nil {
							return nil, tc.findErr
						}
						return stored, nil
					},
					revokeByIDFn: func(int64) error { return tc.revokeErr },
				},
				&mockUserRepo{}, &mockUserIdentityRepo{}, &mockAuthEventService{})

			oerr := svc.Revoke(context.Background(), OAuthRevokeRequestDTO{Token: "t"}, OAuthClientCredentials{ClientID: "my-client"})
			if tc.want == "" {
				require.Nil(t, oerr)
				return
			}
			require.NotNil(t, oerr)
			assert.Equal(t, tc.want, oerr.Code)
		})
	}
}

func TestLogout_FailureIsNotSignedOut(t *testing.T) {
	ctx := context.Background()
	initTestJWTKeysService(t)
	idToken, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub-123", "https://auth.example.com", "my-client", "default-provider", &jwt.UserProfile{}, "", nil)
	require.NoError(t, err)

	newSvc := func(findErr, endErr error, logged *int) *oauthSessionService {
		svc := newOAuthSessionSvc(nil,
			&mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) {
				if findErr != nil {
					return nil, findErr
				}
				return &User{UserID: 42, UserUUID: uuid.New()}, nil
			}},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{}).(*oauthSessionService)
		svc.authEventService = &tallyAuthEvents{logged: logged}
		svc.sessions = &recordingSessionEnder{err: endErr}
		return svc
	}
	for name, svc := range map[string]func(*int) *oauthSessionService{
		"the user could not be read":     func(n *int) *oauthSessionService { return newSvc(errors.New("db down"), nil, n) },
		"the session could not be ended": func(n *int) *oauthSessionService { return newSvc(nil, errors.New("db down"), n) },
	} {
		t.Run(name, func(t *testing.T) {
			logged := 0
			_, oerr := svc(&logged).EndSession(ctx, OAuthEndSessionRequestDTO{IDTokenHint: idToken, ClientID: "my-client"})
			require.NotNil(t, oerr)
			assert.Equal(t, "server_error", oerr.Code)

			logoutToken, err := jwt.GenerateLogoutToken("https://auth.example.com", "my-client", "user-sub-789", "")
			require.NoError(t, err)
			oerr = svc(&logged).BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: logoutToken})
			require.NotNil(t, oerr)
			assert.Equal(t, "server_error", oerr.Code)
			assert.Zero(t, logged, "no logout is recorded for a user who is still signed in")
		})
	}
}

// PLT-054: a token whose revocation could not be read is not an invalid token.
func TestTokenExchange_UnknownRevocationIsServerError(t *testing.T) {
	initTestJWTKeysService(t)
	subject := exchangeSubjectToken(t, nil)
	orig := oauthTokenExchangeValidateTokenWithContext
	defer func() { oauthTokenExchangeValidateTokenWithContext = orig }()

	for _, unreadable := range []string{subject, "actor"} {
		oauthTokenExchangeValidateTokenWithContext = func(ctx context.Context, raw string) (jwtlib.MapClaims, error) {
			if raw == unreadable {
				return nil, jwt.ErrRevocationUnknown
			}
			return orig(ctx, raw)
		}
		db, mock := newMockDB(t)
		expectTokenExchangeClientLookup(mock)
		_, oerr := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{}).Exchange(context.Background(), OAuthTokenExchangeRequestDTO{
			SubjectToken: subject, SubjectTokenType: tokenTypeAccessToken,
			ActorToken: "actor", ActorTokenType: tokenTypeAccessToken,
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	}
}

// PLT-055: "is PKCE required" is not answered from defaults.
func TestCheckPKCEPolicy_UnreadableSettings(t *testing.T) {
	client := &Client{ClientID: 10, TenantID: 7}
	_, oerr := checkPKCEPolicy(context.Background(), unreadableSettings{}, client, "", "")
	require.NotNil(t, oerr)
	assert.Equal(t, "server_error", oerr.Code)

	_, oerr = withReadableSettings(context.Background(), nil, client)
	assert.Nil(t, oerr, "a service built without settings runs on defaults")
}

type unreadableSettings struct {
	secpolicy.SecuritySettingRepository
}

func (unreadableSettings) FindByTenantID(context.Context, int64) (*secpolicy.SecuritySetting, error) {
	return nil, errors.New("db down")
}
