//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/maintainerd/maintainerd-auth/internal/user"
)

// TestEmailVerified_ClearsUnverifiedPhone (AUN-016): when an account's email
// becomes verified, a phone nobody has proven is dropped, so a registrant who
// typed their own phone before the email owner proved the email cannot use it
// for SMS login. A verified phone is kept.
func TestEmailVerified_ClearsUnverifiedPhone(t *testing.T) {
	a := seedTenant(t)
	repo := user.NewUserRepository(env.DB)

	newUser := func(phone string, phoneVerified bool) uuid.UUID {
		t.Helper()
		id := uuid.New()
		require.NoError(t, env.DB.Exec(`INSERT INTO users (user_uuid, tenant_id, username, phone, is_phone_verified)
			VALUES (?, ?, ?, ?, ?)`, id, a.tenant, "u-"+id.String()[:8], phone, phoneVerified).Error)
		return id
	}
	phoneOf := func(id uuid.UUID) *string {
		t.Helper()
		var p *string
		require.NoError(t, env.DB.Raw(`SELECT phone FROM users WHERE user_uuid = ?`, id).Scan(&p).Error)
		return p
	}

	// The update map the verification flows pass (magic link, email OTP, admin verify).
	verify := func(id uuid.UUID) error {
		_, err := repo.UpdateByUUID(context.Background(), id, map[string]any{
			"is_email_verified": true,
			"email_verified_at": time.Now(),
			"phone":             gorm.Expr(shared.ClearUnverifiedPhoneSQL),
		})
		return err
	}

	t.Run("update map: unverified phone is cleared", func(t *testing.T) {
		id := newUser("+15550000001", false)
		require.NoError(t, verify(id))
		assert.Nil(t, phoneOf(id))
	})

	t.Run("update map: verified phone is kept", func(t *testing.T) {
		id := newUser("+15550000002", true)
		require.NoError(t, verify(id))
		require.NotNil(t, phoneOf(id))
		assert.Equal(t, "+15550000002", *phoneOf(id))
	})

	t.Run("SetEmailVerified: unverified phone is cleared, verified kept", func(t *testing.T) {
		unverified, verified := newUser("+15550000003", false), newUser("+15550000004", true)
		require.NoError(t, repo.SetEmailVerified(context.Background(), unverified, true))
		require.NoError(t, repo.SetEmailVerified(context.Background(), verified, true))
		assert.Nil(t, phoneOf(unverified))
		assert.NotNil(t, phoneOf(verified))
	})
}
