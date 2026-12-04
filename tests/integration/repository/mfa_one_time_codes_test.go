//go:build integration

package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/mfa"
	"github.com/maintainerd/maintainerd-auth/internal/notifier"
)

func insertOTP(t *testing.T, userID int64, channel, recipient string, expires time.Time) int64 {
	t.Helper()
	var id int64
	require.NoError(t, env.DB.Raw(`INSERT INTO user_otps (user_otp_uuid, user_id, channel, recipient, otp_hash, expires_at)
		VALUES (?, ?, ?, ?, 'hash', ?) RETURNING user_otp_id`, uuid.New(), userID, channel, recipient, expires).Scan(&id).Error)
	return id
}

// TestUserOTP_LookupIsBoundToUserPurposeAndLifetime (TST-009 cases 6-9) on
// real Postgres: the SMS and email OTP verify paths find a code only through
// FindValid, so its predicate is what keeps a code to its owner, its purpose
// (channel), its recipient and its lifetime, and MarkUsed / RecordFailure are
// what make it single use and attempt-limited.
func TestUserOTP_LookupIsBoundToUserPurposeAndLifetime(t *testing.T) {
	a, b := seedTenant(t), seedTenant(t)
	repo := notifier.NewUserOTPRepository(env.DB)
	later := time.Now().Add(5 * time.Minute)
	const phone = "+15555550142"

	live := insertOTP(t, a.user, "sms", phone, later)
	insertOTP(t, a.user, "sms", phone, time.Now().Add(-time.Second)) // expired
	insertOTP(t, a.user, "sms_login", "+15555550143", later)         // another purpose
	insertOTP(t, b.user, "email", "shared@example.test", later)      // another user

	got, err := repo.FindValid(context.Background(), a.user, "sms", phone)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, live, got.UserOTPID, "only the live code matches")

	for name, q := range map[string]struct {
		user               int64
		channel, recipient string
	}{
		"another user's code":     {a.user, "email", "shared@example.test"},
		"another purpose":         {a.user, "sms", "+15555550143"},
		"another recipient":       {a.user, "sms", "+15555550199"},
		"MFA code used for login": {a.user, "sms_login", phone},
	} {
		got, err := repo.FindValid(context.Background(), q.user, q.channel, q.recipient)
		require.NoError(t, err, name)
		assert.Nil(t, got, name)
	}

	t.Run("single use", func(t *testing.T) {
		require.NoError(t, repo.MarkUsed(context.Background(), live))
		assert.True(t, errors.Is(repo.MarkUsed(context.Background(), live), notifier.ErrOTPAlreadyUsed), "a second consume loses")
		got, err := repo.FindValid(context.Background(), a.user, "sms", phone)
		require.NoError(t, err)
		assert.Nil(t, got, "a used code is never found again")
	})

	t.Run("wrong attempts burn the code at the limit", func(t *testing.T) {
		id := insertOTP(t, a.user, "email", "a@example.test", later)
		for i := 0; i < 3; i++ {
			require.NoError(t, repo.RecordFailure(context.Background(), id, 3))
		}
		got, err := repo.FindValid(context.Background(), a.user, "email", "a@example.test")
		require.NoError(t, err)
		assert.Nil(t, got, "the third failure spends the code, so the right code is refused after it")
	})
}

// TestWebAuthnChallenge_ConsumeOnce (TST-009 case 14) on real Postgres: a
// challenge is consumed once, only for its own operation, and never after
// expiry.
func TestWebAuthnChallenge_ConsumeOnce(t *testing.T) {
	a := seedTenant(t)
	repo := mfa.NewWebAuthnChallengeRepository(env.DB)
	insert := func(op string, expires time.Time) string {
		c := uuid.NewString()
		require.NoError(t, env.DB.Exec(`INSERT INTO webauthn_challenges (tenant_id, user_id, challenge, operation, rp_id, expires_at)
			VALUES (?, ?, ?, ?, 'example.test', ?)`, a.tenant, a.user, c, op, expires).Error)
		return c
	}
	later := time.Now().Add(5 * time.Minute)

	c := insert("authentication", later)
	assert.ErrorIs(t, repo.Consume(context.Background(), c, "registration"), gorm.ErrRecordNotFound, "another ceremony cannot spend it")
	require.NoError(t, repo.Consume(context.Background(), c, "authentication"))
	assert.ErrorIs(t, repo.Consume(context.Background(), c, "authentication"), gorm.ErrRecordNotFound, "second use")

	expired := insert("authentication", time.Now().Add(-time.Second))
	assert.ErrorIs(t, repo.Consume(context.Background(), expired, "authentication"), gorm.ErrRecordNotFound, "expired")
	assert.ErrorIs(t, repo.Consume(context.Background(), uuid.NewString(), "authentication"), gorm.ErrRecordNotFound, "unknown")
}
