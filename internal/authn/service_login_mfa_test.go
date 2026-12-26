package authn

import (
	"context"
	"encoding/json"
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

// mockMFAAuthenticator implements MFAFactorAuthenticator for login MFA tests.
type mockMFAAuthenticator struct {
	verifyFactorFn func(userID int64, method, code string, assertion []byte) ([]string, error)
	sendSMSFn      func(userID int64) error
	beginWAFn      func(userID int64) (json.RawMessage, error)
	enrolledFn     func(userID int64) ([]string, error)
}

func (m *mockMFAAuthenticator) EnrolledMFAMethods(_ context.Context, userID int64) ([]string, error) {
	if m.enrolledFn != nil {
		return m.enrolledFn(userID)
	}
	return nil, nil
}

func (m *mockMFAAuthenticator) VerifyFactor(_ context.Context, userID int64, method, code string, assertion []byte) ([]string, error) {
	if m.verifyFactorFn != nil {
		return m.verifyFactorFn(userID, method, code, assertion)
	}
	return []string{"pwd", "otp"}, nil
}

func (m *mockMFAAuthenticator) SendSMSChallenge(_ context.Context, userID int64) error {
	if m.sendSMSFn != nil {
		return m.sendSMSFn(userID)
	}
	return nil
}

func (m *mockMFAAuthenticator) SendEmailOTPChallenge(_ context.Context, _ int64) error {
	return nil
}

func (m *mockMFAAuthenticator) BeginWebAuthnLogin(_ context.Context, userID int64) (json.RawMessage, error) {
	if m.beginWAFn != nil {
		return m.beginWAFn(userID)
	}
	return json.RawMessage(`{}`), nil
}

func TestLoginMFAMethodAllowed(t *testing.T) {
	tests := []struct {
		name   string
		raw    any
		method string
		want   bool
	}{
		{name: "empty method rejected", raw: []any{"totp"}, method: "", want: false},
		{name: "listed method allowed", raw: []any{"totp", "webauthn"}, method: "webauthn", want: true},
		{name: "unlisted method rejected", raw: []any{"totp"}, method: "sms", want: false},
		{name: "non-list claim rejected", raw: "totp", method: "totp", want: false},
		{name: "nil claim rejected", raw: nil, method: "totp", want: false},
		{name: "non-string values ignored", raw: []any{123, "totp"}, method: "sms", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, loginMFAMethodAllowed(tt.raw, tt.method))
		})
	}
}

func TestCompleteMFALogin_Guards(t *testing.T) {
	t.Run("nil authenticator is not configured", func(t *testing.T) {
		svc := &loginService{}
		_, err := svc.CompleteMFALogin(context.Background(), "tok", "totp", "123456", nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "MFA is not configured")
	})

	t.Run("invalid challenge token rejected", func(t *testing.T) {
		svc := &loginService{mfaAuthenticator: &mockMFAAuthenticator{}}
		_, err := svc.CompleteMFALogin(context.Background(), "not-a-jwt", "totp", "123456", nil, nil, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired MFA challenge")
	})
}

func TestCompleteMFALogin_PreservesMagicLinkAsPrimaryAMR(t *testing.T) {
	initTestJWTKeysService(t)
	userUUID := uuid.New()
	user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Username: "magic-user", Status: shared.StatusActive}
	challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(
		context.Background(), userUUID.String(), buildActiveClient().ClientUUID.String(), time.Minute, platformjwt.AMRMagicLink, []string{"totp"},
	)
	require.NoError(t, err)
	clientID := "test-client"
	svc := &loginService{
		minter:   platformjwt.Minter{},
		userRepo: &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return user, nil }},
		clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return buildActiveClient(), nil
		}},
		userIdentityRepo: &mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
			return &UserIdentity{Sub: "magic-sub"}, nil
		}},
		authEventService: &mockAuthEventService{},
		mfaAuthenticator: &mockMFAAuthenticator{verifyFactorFn: func(int64, string, string, []byte) ([]string, error) {
			return []string{platformjwt.AMRPassword, platformjwt.AMROTP}, nil
		}},
	}

	resp, err := svc.CompleteMFALogin(context.Background(), challenge, "totp", "123456", nil, &clientID, nil)

	require.NoError(t, err)
	claims, err := platformjwt.ValidateTokenWithContext(context.Background(), resp.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, []any{platformjwt.AMRMagicLink, platformjwt.AMROTP}, claims["amr"])
	assert.Equal(t, platformjwt.ACRLevel2, claims["acr"])
}

func TestCompleteMFALogin_CreatesMaintainerdIdentityWhenMissing(t *testing.T) {
	initTestJWTKeysService(t)
	userUUID := uuid.New()
	user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Username: "mfa-user", Status: shared.StatusActive}
	challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), userUUID.String(), buildActiveClient().ClientUUID.String(), time.Minute, "", []string{"webauthn"})
	require.NoError(t, err)
	clientID := "test-client"
	maintainerdIDP := &IdentityProvider{IdentityProviderID: 7, Provider: shared.IDPProviderMaintainerd, ProviderType: shared.IDPTypeSystem, IsSystem: true}
	googleIDP := &IdentityProvider{IdentityProviderID: 8, Provider: shared.IDPProviderGoogle}
	connections := []ClientIdentityProvider{
		{IdentityProviderID: 8, Enabled: true, IsDefault: true, IdentityProvider: googleIDP},
		{IdentityProviderID: 7, Enabled: true, IdentityProvider: maintainerdIDP},
	}
	client := buildActiveClient()
	client.ClientID = 99
	client.IdentityProviderID = 8
	client.IdentityProvider = googleIDP
	client.ConnectedProviders = &connections
	var created *UserIdentity
	svc := &loginService{
		minter:   platformjwt.Minter{},
		userRepo: &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return user, nil }},
		clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return client, nil
		}},
		userIdentityRepo: &mockUserIdentityRepo{
			findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil },
			createFn: func(identity *UserIdentity) (*UserIdentity, error) {
				created = identity
				return identity, nil
			},
		},
		authEventService: &mockAuthEventService{},
		mfaAuthenticator: &mockMFAAuthenticator{verifyFactorFn: func(int64, string, string, []byte) ([]string, error) {
			return []string{platformjwt.AMRPassword, "hwk"}, nil
		}},
	}

	resp, err := svc.CompleteMFALogin(context.Background(), challenge, "webauthn", "", []byte(`{}`), &clientID, nil)

	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, int64(1), created.TenantID)
	assert.Equal(t, user.UserID, created.UserID)
	// The identity is created against the client's connected identity provider,
	// never against the client itself — user_identities has no client_id.
	assert.Equal(t, int64(7), created.IdentityProviderID)
	assert.Equal(t, shared.ProviderMaintainerd, created.Provider)
	assert.NotEmpty(t, created.Sub)
	claims, err := platformjwt.ValidateTokenWithContext(context.Background(), resp.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, created.Sub, claims["sub"])
	assert.Equal(t, platformjwt.ACRLevel2, claims["acr"])
}

// AUN-001: the login MFA second step must only ever finish the login it was
// issued for — same purpose, same client, user's own tenant.
func TestCompleteMFALogin_ChallengeBinding(t *testing.T) {
	initTestJWTKeysService(t)
	userUUID := uuid.New()
	clientID := "test-client"

	newService := func(user *User, client *Client, verified *bool, created *bool) *loginService {
		return &loginService{
			minter:     platformjwt.Minter{},
			userRepo:   &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return user, nil }},
			clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return client, nil }},
			userIdentityRepo: &mockUserIdentityRepo{
				findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) { return nil, nil },
				createFn: func(identity *UserIdentity) (*UserIdentity, error) {
					*created = true
					return identity, nil
				},
			},
			authEventService: &mockAuthEventService{},
			mfaAuthenticator: &mockMFAAuthenticator{verifyFactorFn: func(int64, string, string, []byte) ([]string, error) {
				*verified = true
				return []string{platformjwt.AMRPassword, platformjwt.AMROTP}, nil
			}},
		}
	}
	systemIDPClient := func(tenantID int64) *Client {
		client := buildActiveClient()
		client.ClientUUID = uuid.New()
		client.TenantID = tenantID
		client.IdentityProvider = &IdentityProvider{IdentityProviderID: 7, IsSystem: true, ProviderType: shared.IDPTypeSystem}
		return client
	}

	t.Run("user of another tenant is refused and no identity is planted", func(t *testing.T) {
		user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Status: shared.StatusActive}
		victimClient := systemIDPClient(2)
		challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), userUUID.String(), victimClient.ClientUUID.String(), time.Minute, "", []string{"totp"})
		require.NoError(t, err)
		var verified, created bool

		_, err = newService(user, victimClient, &verified, &created).CompleteMFALogin(context.Background(), challenge, "totp", "123456", nil, &clientID, nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.False(t, created, "no user_identities row may be created in a foreign tenant")
	})

	t.Run("a step-up challenge cannot finish a login", func(t *testing.T) {
		user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Status: shared.StatusActive}
		stepUp, err := platformjwt.GenerateStepUpChallengeTokenWithContext(context.Background(), userUUID.String(), time.Minute, []string{"totp"})
		require.NoError(t, err)
		var verified, created bool

		_, err = newService(user, systemIDPClient(1), &verified, &created).CompleteMFALogin(context.Background(), stepUp, "totp", "123456", nil, &clientID, nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired MFA challenge")
		assert.False(t, verified, "the factor must not be checked for a wrong-purpose token")
		assert.False(t, created)
	})

	t.Run("a challenge for client A is refused at client B in the same tenant", func(t *testing.T) {
		user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Status: shared.StatusActive}
		challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), userUUID.String(), uuid.NewString(), time.Minute, "", []string{"totp"})
		require.NoError(t, err)
		var verified, created bool

		_, err = newService(user, systemIDPClient(1), &verified, &created).CompleteMFALogin(context.Background(), challenge, "totp", "123456", nil, &clientID, nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "authentication failed")
		assert.False(t, verified, "the factor must not be checked for another client's challenge")
		assert.False(t, created)
	})

	t.Run("bound challenge for the user's own tenant completes at acr=2 with auth_time", func(t *testing.T) {
		user := &User{UserID: 42, UserUUID: userUUID, TenantID: 1, Status: shared.StatusActive}
		client := systemIDPClient(1)
		challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), userUUID.String(), client.ClientUUID.String(), time.Minute, "", []string{"totp"})
		require.NoError(t, err)
		var verified, created bool

		resp, err := newService(user, client, &verified, &created).CompleteMFALogin(context.Background(), challenge, "totp", "123456", nil, &clientID, nil)

		require.NoError(t, err)
		assert.True(t, verified)
		claims, err := platformjwt.ValidateTokenWithContext(context.Background(), resp.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, platformjwt.ACRLevel2, claims["acr"])
		assert.InDelta(t, float64(time.Now().Unix()), claims["auth_time"], 5)
	})
}

func TestSendMFALoginSMS_Guards(t *testing.T) {
	t.Run("nil authenticator", func(t *testing.T) {
		svc := &loginService{}
		err := svc.SendMFALoginSMS(context.Background(), "tok")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "MFA is not configured")
	})

	t.Run("invalid challenge token", func(t *testing.T) {
		svc := &loginService{mfaAuthenticator: &mockMFAAuthenticator{}}
		err := svc.SendMFALoginSMS(context.Background(), "not-a-jwt")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired MFA challenge")
	})

	t.Run("challenge allowed methods must include sms", func(t *testing.T) {
		initTestJWTKeysService(t)
		userUUID := uuid.New()
		const userID int64 = 42
		challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), userUUID.String(), "", time.Minute, "", []string{"totp"})
		require.NoError(t, err)
		svc := &loginService{
			userRepo:         &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return &User{UserID: userID, UserUUID: userUUID}, nil }},
			mfaAuthenticator: &mockMFAAuthenticator{},
		}

		err = svc.SendMFALoginSMS(context.Background(), challenge)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "MFA method not allowed: sms")
	})
}

func TestBeginMFALoginWebAuthn_Guards(t *testing.T) {
	t.Run("invalid challenge token", func(t *testing.T) {
		svc := &loginService{mfaAuthenticator: &mockMFAAuthenticator{}}
		_, err := svc.BeginMFALoginWebAuthn(context.Background(), "not-a-jwt")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired MFA challenge")
	})

	t.Run("challenge allowed methods must include webauthn", func(t *testing.T) {
		initTestJWTKeysService(t)
		userUUID := uuid.New()
		const userID int64 = 42
		challenge, err := platformjwt.GenerateLoginMFAChallengeTokenWithContext(context.Background(), userUUID.String(), "", time.Minute, "", []string{"totp"})
		require.NoError(t, err)
		svc := &loginService{
			userRepo:         &mockUserRepo{findByUUIDFn: func(any, ...string) (*User, error) { return &User{UserID: userID, UserUUID: userUUID}, nil }},
			mfaAuthenticator: &mockMFAAuthenticator{},
		}

		_, err = svc.BeginMFALoginWebAuthn(context.Background(), challenge)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "MFA method not allowed: webauthn")
	})
}

// OAU-006: a federated login of an MFA-required tenant or client is followed by
// the login MFA step instead of being refused.
func TestFederatedMFAChallenge(t *testing.T) {
	user := &User{UserID: 1, UserUUID: uuid.New(), Status: "active", CreatedAt: time.Now()}
	newSvc := func(mode string, enrolled []string) *loginService {
		return &loginService{
			userRepo: &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) { return user, nil }},
			clientRepo: &mockClientRepo{findByUUIDAndTenantIDFn: func(id uuid.UUID, tenantID int64) (*Client, error) {
				return &Client{ClientID: 7, ClientUUID: id, TenantID: tenantID}, nil
			}},
			securitySettingRepo: &mockSecuritySettingRepo{findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
				return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON(`{"mode":"` + mode + `"}`)}, nil
			}},
			mfaAuthenticator: &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return enrolled, nil }},
		}
	}

	t.Run("challenges with the federated first factor even when the tenant mode is optional", func(t *testing.T) {
		initTestJWTKeysService(t)
		resp, err := newSvc("optional", []string{"totp"}).FederatedMFAChallenge(context.Background(), 1, uuid.New(), 1, 7, "up-sid")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.MFARequired)
		assert.Equal(t, []string{"totp"}, resp.MFAAllowedMethods)
		claims, err := platformjwt.ValidateLoginMFAChallengeToken(context.Background(), *resp.MFAChallengeToken)
		require.NoError(t, err)
		assert.Equal(t, platformjwt.AMRFederated, claims["primary_amr"])
	})

	t.Run("refuses when the user has no second factor", func(t *testing.T) {
		resp, err := newSvc("enforced", nil).FederatedMFAChallenge(context.Background(), 1, uuid.New(), 1, 7, "up-sid")
		require.Error(t, err)
		assert.Nil(t, resp)
	})

	t.Run("unknown user is refused", func(t *testing.T) {
		svc := newSvc("enforced", []string{"totp"})
		svc.userRepo = &mockUserRepo{findByIDFn: func(any, ...string) (*User, error) { return nil, nil }}
		_, err := svc.FederatedMFAChallenge(context.Background(), 1, uuid.New(), 1, 7, "up-sid")
		require.Error(t, err)
	})
}

func TestMagicLinkMFAChallenge(t *testing.T) {
	settingRepo := func(config string) *mockSecuritySettingRepo {
		return &mockSecuritySettingRepo{
			findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
				return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON([]byte(config))}, nil
			},
		}
	}
	user := &User{UserID: 1, UserUUID: uuid.New(), CreatedAt: time.Now()}

	t.Run("disabled skips MFA even when a factor is enrolled", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"disabled","allowed_methods":["totp"]}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"totp"}, nil }},
		}

		resp, err := svc.MagicLinkMFAChallenge(context.Background(), user, &Client{TenantID: 1})

		require.NoError(t, err)
		assert.Nil(t, resp)
	})

	t.Run("optional skips MFA when the user has no enrolled factor", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"optional","allowed_methods":["totp"]}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return nil, nil }},
		}

		resp, err := svc.MagicLinkMFAChallenge(context.Background(), user, &Client{TenantID: 1})

		require.NoError(t, err)
		assert.Nil(t, resp)
	})

	t.Run("optional challenges when a non-email factor is enrolled", func(t *testing.T) {
		initTestJWTKeysService(t)
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"optional","allowed_methods":["email_otp","totp"],"allow_email_otp":true}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"email_otp", "totp"}, nil }},
		}

		resp, err := svc.MagicLinkMFAChallenge(context.Background(), user, &Client{TenantID: 1})

		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.MFARequired)
		assert.Equal(t, []string{"totp"}, resp.MFAAllowedMethods)
		claims, err := platformjwt.ValidateLoginMFAChallengeToken(context.Background(), *resp.MFAChallengeToken)
		require.NoError(t, err)
		assert.Equal(t, platformjwt.AMRMagicLink, claims["primary_amr"])
	})

	t.Run("email OTP alone cannot satisfy magic-link MFA", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"optional","allowed_methods":["email_otp"],"allow_email_otp":true}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"email_otp"}, nil }},
		}

		resp, err := svc.MagicLinkMFAChallenge(context.Background(), user, &Client{TenantID: 1})

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "no supported second factor")
	})

	t.Run("enforced blocks when no factor is enrolled", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"enforced","allowed_methods":["totp"],"grace_period_days":30}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return nil, nil }},
		}

		resp, err := svc.MagicLinkMFAChallenge(context.Background(), user, &Client{TenantID: 1})

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "no supported second factor")
	})
}

// SMSMFAChallenge is what closes the enforced-MFA bypass on SMS login: an SMS
// OTP is a single possession factor, so an enforced tenant must still be
// challenged for a distinct second factor instead of walking in at acr=1.
func TestSMSMFAChallenge(t *testing.T) {
	settingRepo := func(config string) *mockSecuritySettingRepo {
		return &mockSecuritySettingRepo{
			findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
				return &secpolicy.SecuritySetting{MFAConfig: datatypes.JSON([]byte(config))}, nil
			},
		}
	}
	user := &User{UserID: 1, UserUUID: uuid.New(), CreatedAt: time.Now()}

	t.Run("disabled lets SMS login proceed at acr=1", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"disabled","allowed_methods":["totp"]}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"totp"}, nil }},
		}
		resp, err := svc.SMSMFAChallenge(context.Background(), user, &Client{TenantID: 1})
		require.NoError(t, err)
		assert.Nil(t, resp, "disabled mode must not challenge")
	})

	t.Run("optional with no primary factor lets SMS login proceed", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"optional","allowed_methods":["totp"]}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return nil, nil }},
		}
		resp, err := svc.SMSMFAChallenge(context.Background(), user, &Client{TenantID: 1})
		require.NoError(t, err)
		assert.Nil(t, resp)
	})

	t.Run("enforced challenges for a distinct second factor", func(t *testing.T) {
		initTestJWTKeysService(t)
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"enforced","allowed_methods":["sms","totp"],"allow_sms":true}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"sms", "totp"}, nil }},
		}
		resp, err := svc.SMSMFAChallenge(context.Background(), user, &Client{TenantID: 1})
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.MFARequired)
		// sms is excluded — it is the same phone the OTP arrived on, not a
		// distinct factor.
		assert.Equal(t, []string{"totp"}, resp.MFAAllowedMethods)
		claims, err := platformjwt.ValidateLoginMFAChallengeToken(context.Background(), *resp.MFAChallengeToken)
		require.NoError(t, err)
		assert.Equal(t, platformjwt.AMRSMS, claims["primary_amr"])
	})

	// SMS is the only enrolled factor and the tenant enforces MFA: because sms
	// is excluded there is nothing left, so the login must be blocked rather than
	// silently downgraded to acr=1.
	t.Run("enforced blocks when SMS is the only factor", func(t *testing.T) {
		svc := &loginService{
			securitySettingRepo: settingRepo(`{"mode":"enforced","allowed_methods":["sms"],"allow_sms":true}`),
			mfaAuthenticator:    &mockMFAAuthenticator{enrolledFn: func(int64) ([]string, error) { return []string{"sms"}, nil }},
		}
		resp, err := svc.SMSMFAChallenge(context.Background(), user, &Client{TenantID: 1})
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "no supported second factor")
	})
}
