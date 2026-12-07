package mfa

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lib/pq"
	authjwt "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ARC-022: the elevated step-up token, minted for real, keeps the session's
// subject, client, realm, scope and sid, is addressed to the client and is
// issued by this server at acr=2.
func TestMFAService_VerifyStepUp_MintedClaims(t *testing.T) {
	initMFATestKeys(t, "https://auth.example.com")
	secret := "JBSWY3DPEHPK3PXP"
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	originalValidate := validateStepUpChallengeToken
	t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
	validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
		return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
	}
	svc := &mfaService{
		minter:           authjwt.Minter{},
		users:            &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
		mfaTotpRepo:      &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
		authEventService: &mockAuthEventService{},
	}
	stepUpTenant := uuid.New()
	ctx := middleware.ContextWithJWTClaims(t.Context(), &middleware.JWTClaims{
		Sub: "identity-sub-001", ClientID: "client-123", ProviderID: "acme", Scope: "openid profile", SessionID: "session-789", TenantUUID: stepUpTenant,
	})

	got, err := svc.VerifyStepUp(ctx, StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: code}, mfaTestUserID)
	require.NoError(t, err)
	claims, err := authjwt.ValidateAccessTokenWithContext(context.Background(), got.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "https://auth.example.com", claims["iss"])
	assert.Equal(t, "client-123", claims["aud"])
	assert.Equal(t, "client-123", claims["client_id"])
	assert.Equal(t, "identity-sub-001", claims["sub"])
	assert.Equal(t, "acme", claims["provider_id"])
	assert.Equal(t, "openid profile", claims["scope"])
	assert.Equal(t, "session-789", claims["sid"])
	assert.Equal(t, authjwt.ACRLevel2, claims["acr"])
	assert.NotNil(t, claims["auth_time"])
	// ARC-022: the elevated token keeps the session token's tenant.
	assert.Equal(t, stepUpTenant.String(), claims["tenant_id"])
}

// The elevated token replaces the browser's access cookie (UIX-114), so it must
// end when the token it replaces ends: never outlive a short tenant policy, never
// sign a long one out early. Without an exp it falls back to the default TTL.
func TestMFAService_VerifyStepUp_KeepsSessionExpiry(t *testing.T) {
	initMFATestKeys(t, "https://auth.example.com")
	secret := "JBSWY3DPEHPK3PXP"
	originalValidate := validateStepUpChallengeToken
	t.Cleanup(func() { validateStepUpChallengeToken = originalValidate })
	validateStepUpChallengeToken = func(string) (jwtlib.MapClaims, error) {
		return jwtlib.MapClaims{"sub": mfaTestUserUUID.String(), "allowed_methods": []any{"totp"}}, nil
	}

	for name, tc := range map[string]struct {
		exp  int64
		want time.Duration
	}{
		"short tenant policy": {exp: time.Now().Add(5 * time.Minute).Unix(), want: 5 * time.Minute},
		"long tenant policy":  {exp: time.Now().Add(60 * time.Minute).Unix(), want: 60 * time.Minute},
		"no exp claim":        {exp: 0, want: authjwt.AccessTokenTTL},
	} {
		t.Run(name, func(t *testing.T) {
			code, err := totp.GenerateCode(secret, time.Now())
			require.NoError(t, err)
			svc := &mfaService{
				minter:           authjwt.Minter{},
				users:            &mockUserAccounts{findByUUID: &shared.UserAccount{UserID: mfaTestUserID}, findByID: &shared.UserAccount{UserID: mfaTestUserID, UserUUID: mfaTestUserUUID}},
				mfaTotpRepo:      &mockMFATOTPSecretRepo{findByUserID: &UserMFATOTPSecret{Secret: sealTOTPSecret(t, secret), IsEnabled: true}, markAccepted: true},
				authEventService: &mockAuthEventService{},
			}
			ctx := middleware.ContextWithJWTClaims(t.Context(), &middleware.JWTClaims{
				Sub: "identity-sub-001", ClientID: "client-123", ProviderID: "acme", SessionID: "session-789", TenantUUID: uuid.New(), Exp: tc.exp,
			})

			got, err := svc.VerifyStepUp(ctx, StepUpVerifyRequestDTO{ChallengeToken: "challenge", Method: "totp", Code: code}, mfaTestUserID)
			require.NoError(t, err)
			assert.InDelta(t, tc.want.Seconds(), float64(got.ExpiresIn), 2)
			claims, err := authjwt.ValidateAccessTokenWithContext(context.Background(), got.AccessToken)
			require.NoError(t, err)
			exp, _ := claims["exp"].(float64)
			assert.InDelta(t, float64(time.Now().Add(tc.want).Unix()), exp, 2)
		})
	}
}

// UIX-103: a step-up raises the browser session row that OAuth codes read
// acr/amr/auth_time from, so an authorize request asking acr_values=2 gets an
// ID token that says acr 2 after the hosted login's step-up.
func TestMFAService_ElevateSession(t *testing.T) {
	db, mock := newMockGormDB(t)
	sid := uuid.New()
	mock.ExpectExec(`UPDATE user_sessions SET acr = .*auth_time = .*amr = .*WHERE user_session_uuid = .* AND user_id = .* AND revoked_at IS NULL`).
		WithArgs("2", sqlmock.AnyArg(), pq.StringArray{"otp"}, sid, int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	(&mfaService{db: db}).elevateSession(t.Context(), 7, sid.String(), []string{"otp"})

	require.NoError(t, mock.ExpectationsWereMet())
}

// A token with no session id (non-browser caller) has nothing to raise.
func TestMFAService_ElevateSession_NoSession(t *testing.T) {
	db, mock := newMockGormDB(t)
	(&mfaService{db: db}).elevateSession(t.Context(), 7, "", []string{"otp"})
	require.NoError(t, mock.ExpectationsWereMet())
}
