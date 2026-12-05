package authn

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

type recordingTrustedDeviceRevoker struct{ users []int64 }

func (r *recordingTrustedDeviceRevoker) RevokeAllTrustedDevices(_ context.Context, userID int64) error {
	r.users = append(r.users, userID)
	return nil
}

// resetWithSessionPolicy runs a successful reset for user 42 under the given
// revoke_sessions_on_password_change setting.
func resetWithSessionPolicy(t *testing.T, revokeSessions bool, refresh *recordingRefreshRevoker, trusted *recordingTrustedDeviceRevoker, lockouts ...UserLockoutRepository) {
	t.Helper()
	const tok, userID = "reset-token", int64(42)
	tokenUUID := uuid.New()
	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnRows(validTokenRow(tok, userID, tokenUUID))
	mock.ExpectCommit()

	var lockout UserLockoutRepository
	if len(lockouts) > 0 {
		lockout = lockouts[0]
	}
	sessionCfg := `{"revoke_sessions_on_password_change":false}`
	if revokeSessions {
		sessionCfg = `{"revoke_sessions_on_password_change":true}`
	}
	settings := &mockSecuritySettingRepo{findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
		return &secpolicy.SecuritySetting{SessionConfig: datatypes.JSON([]byte(sessionCfg))}, nil
	}}
	svc := NewResetPasswordService(ResetPasswordServiceDeps{
		DB: db,
		UserRepo: &mockUserRepo{
			findByIDFn: func(any, ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: uuid.New(), Status: shared.StatusActive, Username: "reset-user", Email: "reset-user@example.com"}, nil
			},
			updateByIDFn: func(any, any) (*User, error) { return &User{UserID: userID}, nil },
		},
		UserTokenRepo: &mockUserTokenRepo{
			findByUserIDAndTokenTypeFn: func(int64, string) ([]UserToken, error) {
				return []UserToken{{UserTokenUUID: tokenUUID}}, nil
			},
		},
		ClientRepo:          &mockClientRepo{findSystemFn: func() (*Client, error) { return &Client{ClientID: 1}, nil }},
		SecuritySettingRepo: settings,
		SessionRepo:         &mockUserSessionRepo{},
		RefreshRevoker:      refresh,
		TrustedDevices:      trusted,
		LockoutRepo:         lockout,
	})

	_, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// AUN-017: a reset is the compromise-recovery path, so refresh credentials
// minted under the old password die even when the tenant keeps sessions —
// matching what password change already does.
func TestResetPassword_RevokesRefreshTokensEvenWhenSessionsKept(t *testing.T) {
	for _, revokeSessions := range []bool{true, false} {
		refresh := &recordingRefreshRevoker{}
		resetWithSessionPolicy(t, revokeSessions, refresh, &recordingTrustedDeviceRevoker{})
		assert.Equal(t, []int64{42}, refresh.byUser, "revoke_sessions_on_password_change=%v", revokeSessions)
	}
}

// AUN-018: a reset withdraws every "trusted device" MFA skip, so a browser
// trusted under the old credentials is challenged again.
func TestResetPassword_RevokesTrustedDevices(t *testing.T) {
	trusted := &recordingTrustedDeviceRevoker{}
	resetWithSessionPolicy(t, false, &recordingRefreshRevoker{}, trusted)
	assert.Equal(t, []int64{42}, trusted.users)
}

// AUN-013 (owner decision): a successful reset proves account recovery, so it
// clears the account's lockout — including a permanent one — under every key
// login charges: the account key, the username and the email.
func TestResetPassword_ClearsLockout(t *testing.T) {
	lockouts := &countingLockoutRepo{max: 1, fails: map[string]int{"uid:42": 1, "reset-user": 1, "reset-user@example.com": 1}}
	resetWithSessionPolicy(t, true, &recordingRefreshRevoker{}, &recordingTrustedDeviceRevoker{}, lockouts)
	assert.ElementsMatch(t, []string{"uid:42", "reset-user", "reset-user@example.com"}, lockouts.cleared)
	assert.Empty(t, lockouts.fails)
}
