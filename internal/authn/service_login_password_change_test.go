package authn

import (
	"context"
	"net/url"
	"testing"
	"time"

	jwtlib "github.com/golang-jwt/jwt/v5"

	"github.com/google/uuid"
	platformjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// AUN-022: a forced password change must hand the client a way forward — a
// short-lived signed ticket for the existing /reset-password endpoint — while
// still issuing no session or credential before the change.
func TestLoginPublic_ForcePasswordChange_IssuesResetTicket(t *testing.T) {
	const password = "S3cur3P@ss!"
	initTestJWTKeysService(t)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	idpRepo := &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) { return buildActiveIdentityProvider(), nil }}
	clientRepo := &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }}
	userRepo := &mockUserRepo{findByUsernameFn: func(string) (*User, error) {
		u := buildActiveUser(t, password)
		u.ForcePasswordChange = true
		return u, nil
	}}
	identityRepo := &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-1"}, nil }}
	var created *UserToken
	tokenRepo := &mockUserTokenRepo{createFn: func(tok *UserToken) (*UserToken, error) { created = tok; return tok, nil }}

	svc := &loginService{db: gormDB, clientRepo: clientRepo, userRepo: userRepo, userTokenRepo: tokenRepo, userIdentityRepo: identityRepo, identityProviderRepo: idpRepo, authEventService: &mockAuthEventService{}, minter: platformjwt.Minter{}}
	resp, err := svc.LoginPublic(context.Background(), "force-change-ticket", password, strPtr("client-1"), nil)
	require.NoError(t, err)

	assert.True(t, resp.RequirePasswordChange)
	assert.Empty(t, resp.AccessToken)
	assert.Empty(t, resp.RefreshToken)
	assert.Nil(t, resp.SessionID)

	require.NotEmpty(t, resp.PasswordChangeParams, "client needs a ticket to complete the change")
	values := url.Values{}
	for k, v := range resp.PasswordChangeParams {
		values.Set(k, v)
	}
	signed, err := signedurl.ValidateSignedURL(signedurl.PurposeResetPassword, values)
	require.NoError(t, err, "ticket must pass the /reset-password signature check")
	assert.Equal(t, "test-client", signed["client_id"])
	assert.Empty(t, signed["tenant_id"])

	require.NotNil(t, created)
	assert.Equal(t, shared.TokenTypePasswordReset, created.TokenType)
	assert.Equal(t, hashUserBearerToken(signed["token"]), created.Token, "only the hash is stored")
	require.NotNil(t, created.ExpiresAt)
	assert.WithinDuration(t, time.Now().Add(passwordChangeTicketTTL), *created.ExpiresAt, 5*time.Second)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// Lead review on AUN-022: a breached-password flag means an attacker may hold
// the password. For a user with MFA, the password alone must yield the MFA
// challenge, never the reset ticket — the change comes after the second factor.
func TestLoginPublic_ForcePasswordChange_MFAUserGetsChallengeNotTicket(t *testing.T) {
	const password = "S3cur3P@ss!"
	initTestJWTKeysService(t)
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	user := buildActiveUser(t, password)
	user.ForcePasswordChange = true
	tokenRepo := &mockUserTokenRepo{createFn: func(*UserToken) (*UserToken, error) {
		t.Fatal("no reset ticket may be minted before MFA")
		return nil, nil
	}}
	svc := &loginService{
		db:                   gormDB,
		clientRepo:           &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }},
		userRepo:             &mockUserRepo{findByUsernameFn: func(string) (*User, error) { return user, nil }},
		userTokenRepo:        tokenRepo,
		userIdentityRepo:     &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-1"}, nil }},
		identityProviderRepo: &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) { return buildActiveIdentityProvider(), nil }},
		authEventService:     &mockAuthEventService{},
		minter:               platformjwt.Minter{},
		mfaAuthenticator:     &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"totp"}, nil }},
	}

	resp, err := svc.LoginPublic(context.Background(), "force-change-mfa", password, strPtr("client-1"), nil)
	require.NoError(t, err)
	assert.True(t, resp.MFARequired)
	assert.NotNil(t, resp.MFAChallengeToken)
	assert.Empty(t, resp.PasswordChangeParams)
	assert.Empty(t, resp.AccessToken)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// After the password-login MFA step succeeds, a flagged user gets the reset
// ticket — still no session or credential.
func TestCompleteMFALogin_ForcePasswordChange_IssuesTicketNotTokens(t *testing.T) {
	initTestJWTKeysService(t)
	userUUID := uuid.New()
	user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Username: "flagged", Status: shared.StatusActive, ForcePasswordChange: true}
	challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(
		context.Background(), userUUID.String(), buildActiveClient().ClientUUID.String(), time.Minute, "", []string{"totp"},
	)
	require.NoError(t, err)
	var created *UserToken
	svc := &loginService{
		userRepo:   &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return user, nil }},
		clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return buildActiveClient(), nil }},
		userIdentityRepo: &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "sub-42"}, nil
		}},
		userTokenRepo:    &mockUserTokenRepo{createFn: func(tok *UserToken) (*UserToken, error) { created = tok; return tok, nil }},
		authEventService: &mockAuthEventService{},
		mfaAuthenticator: &mockMFAAuthenticator{},
	}

	resp, err := svc.CompleteMFALogin(context.Background(), challenge, "totp", "123456", nil, strPtr("test-client"), nil)
	require.NoError(t, err)
	assert.True(t, resp.RequirePasswordChange)
	assert.NotEmpty(t, resp.PasswordChangeParams)
	assert.Empty(t, resp.AccessToken)
	assert.Empty(t, resp.RefreshToken)
	require.NotNil(t, created)
	assert.Equal(t, shared.TokenTypePasswordReset, created.TokenType)
}

// UIX-101: the ticket records the factors already proven, so the forced-change
// sign-in does not ask for MFA again. Password-only login records pwd; the
// MFA step records the verified amr.
func TestPasswordChangeTicket_RecordsProvenFactors(t *testing.T) {
	initTestJWTKeysService(t)
	user := &User{UserID: 42, UserUUID: uuid.New(), TenantID: 1, Status: shared.StatusActive}
	svc := &loginService{userTokenRepo: &mockUserTokenRepo{createFn: func(tok *UserToken) (*UserToken, error) { return tok, nil }}}

	for _, tc := range []struct {
		amr  []string
		want string
	}{{[]string{"pwd"}, "pwd"}, {[]string{"pwd", "otp"}, "pwd,otp"}} {
		resp, err := svc.passwordChangeRequiredLoginResponse(context.Background(), user, buildActiveClient(), tc.amr)
		require.NoError(t, err)
		values := url.Values{}
		for k, v := range resp.PasswordChangeParams {
			values.Set(k, v)
		}
		signed, err := signedurl.ValidateSignedURL(signedurl.PurposeResetPassword, values)
		require.NoError(t, err)
		assert.Equal(t, tc.want, signed[passwordChangeTicketAMRParam])
	}
}

// UIX-101: after the change the session carries the proven factors: acr=2 when
// MFA was passed before the change, acr=1 for a password-only account.
func TestIssuePasswordChangeSession(t *testing.T) {
	initTestJWTKeysService(t)
	userUUID := uuid.New()
	newSvc := func(user *User) LoginService {
		return &loginService{
			clientRepo:           &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return buildActiveClient(), nil }},
			userRepo:             &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return user, nil }},
			userTokenRepo:        &mockUserTokenRepo{},
			userIdentityRepo:     &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return &UserIdentity{Sub: "sub-42"}, nil }},
			identityProviderRepo: &mockIdentityProviderRepo{},
			authEventService:     &mockAuthEventService{},
			minter:               platformjwt.Minter{},
		}
	}
	active := func() *User {
		return &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Status: shared.StatusActive}
	}
	acrOf := func(t *testing.T, res *LoginResponseDTO) any {
		claims := jwtlib.MapClaims{}
		_, _, err := jwtlib.NewParser().ParseUnverified(res.AccessToken, claims)
		require.NoError(t, err)
		return claims["acr"]
	}

	t.Run("mfa proven before the change gives acr 2", func(t *testing.T) {
		res, err := newSvc(active()).IssuePasswordChangeSession(context.Background(), userUUID, "test-client", []string{"pwd", "otp"})
		require.NoError(t, err)
		assert.Equal(t, "2", acrOf(t, res))
	})
	t.Run("password only gives acr 1", func(t *testing.T) {
		res, err := newSvc(active()).IssuePasswordChangeSession(context.Background(), userUUID, "test-client", []string{"pwd"})
		require.NoError(t, err)
		assert.Equal(t, "1", acrOf(t, res))
	})
	t.Run("still flagged is refused", func(t *testing.T) {
		u := active()
		u.ForcePasswordChange = true
		_, err := newSvc(u).IssuePasswordChangeSession(context.Background(), userUUID, "test-client", []string{"pwd"})
		require.Error(t, err)
	})
	t.Run("inactive is refused", func(t *testing.T) {
		u := active()
		u.Status = "inactive"
		_, err := newSvc(u).IssuePasswordChangeSession(context.Background(), userUUID, "test-client", []string{"pwd"})
		require.Error(t, err)
	})
}
