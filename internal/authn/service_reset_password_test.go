package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// tokenColumns returns the column set GORM will SELECT for user_tokens.
var tokenColumns = []string{
	"user_token_id", "user_token_uuid", "user_id", "token_type",
	"token", "user_agent", "ip_address", "is_revoked",
	"expires_at", "created_at", "updated_at",
}

func validTokenRow(tok string, userID int64, tuuid uuid.UUID) *sqlmock.Rows {
	future := time.Now().Add(time.Hour)
	return sqlmock.NewRows(tokenColumns).AddRow(
		int64(1), tuuid, userID, shared.TokenTypePasswordReset,
		tok, nil, nil, false,
		&future, time.Now(), nil,
	)
}

func expiredTokenRow(tok string, userID int64, tuuid uuid.UUID) *sqlmock.Rows {
	past := time.Now().Add(-time.Hour)
	return sqlmock.NewRows(tokenColumns).AddRow(
		int64(1), tuuid, userID, shared.TokenTypePasswordReset,
		tok, nil, nil, false,
		&past, time.Now(), nil,
	)
}

func revokedTokenRow(tok string, userID int64, tuuid uuid.UUID) *sqlmock.Rows {
	future := time.Now().Add(time.Hour)
	return sqlmock.NewRows(tokenColumns).AddRow(
		int64(1), tuuid, userID, shared.TokenTypePasswordReset,
		tok, nil, nil, true,
		&future, time.Now(), nil,
	)
}

// strongPassword satisfies ValidatePasswordStrength.
const strongPassword = "Str0ng!Pass#99"

// ---------------------------------------------------------------------------
// ResetPassword
// ---------------------------------------------------------------------------

func TestResetPasswordService_ResetPassword(t *testing.T) {
	tok := "some-token"
	userID := int64(42)
	tokenUUID := uuid.New()
	userUUID := uuid.New()
	clientID := "cid"
	providerID := "pid"

	// ----- Client resolution errors -----

	t.Run("FindDefault error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) { return nil, errors.New("db error") },
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to find auth client")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindDefault nil client → invalid client credentials", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) { return nil, nil },
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid client credentials")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByClientIDAndIdentityProvider error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return nil, errors.New("client lookup error")
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, &clientID, &providerID)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to find auth client")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByClientIDAndIdentityProvider nil → invalid client credentials", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return nil, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, &clientID, &providerID)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid client credentials")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- Token lookup errors -----

	t.Run("token query DB error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnError(errors.New("query error"))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to find reset token")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("no tokens found → invalid or expired reset token", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(sqlmock.NewRows(tokenColumns))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "invalid or expired reset token")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- Token validation errors -----

	t.Run("token expired → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(expiredTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "reset token has expired")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("token revoked → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(revokedTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB:            db,
			UserRepo:      &mockUserRepo{},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "reset token has been revoked")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- User lookup errors -----

	t.Run("FindByID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return nil, errors.New("user db error")
				},
			},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to find user")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByID nil user → user not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return nil, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "user not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- User status check -----

	t.Run("user inactive → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusInactive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "user account is not active")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- Password validation -----

	t.Run("weak password → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, "weak", nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "password must be at least")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- UpdateByID error -----

	t.Run("UpdateByID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
				updateByIDFn: func(_, _ any) (*User, error) {
					return nil, errors.New("update failed")
				},
			},
			UserTokenRepo: &mockUserTokenRepo{},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to update password")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- RevokeByUUID error -----

	t.Run("ConsumeByUUID error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				consumeByUUIDFn: func(_ uuid.UUID) (bool, error) {
					return false, errors.New("revoke failed")
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to revoke reset token")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// AUN-010: a reset link spent by a concurrent request is refused, and the
	// transaction rolls back.
	t.Run("token already spent by a concurrent reset → unauthorized", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				consumeByUUIDFn: func(_ uuid.UUID) (bool, error) { return false, nil },
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "already been used")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- FindByUserIDAndTokenType error -----

	t.Run("FindByUserIDAndTokenType error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return nil, errors.New("find tokens error")
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to find existing tokens")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- Revoke other token error -----

	t.Run("revoke other existing token error → rollback", func(t *testing.T) {
		otherUUID := uuid.New()
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				// The current token is spent via ConsumeByUUID; RevokeByUUID only
				// sees the other token.
				revokeByUUIDFn: func(id uuid.UUID) error {
					return errors.New("revoke other failed")
				},
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return []UserToken{
						{UserTokenUUID: tokenUUID}, // same as current (skipped)
						{UserTokenUUID: otherUUID}, // other token
					}, nil
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to revoke existing token")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// ----- Success cases -----

	t.Run("success with FindDefault (no clientID/providerID)", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectCommit()
		var updateData map[string]any
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive, Email: "test@test.com"}, nil
				},
				updateByIDFn: func(_ any, data any) (*User, error) {
					var ok bool
					updateData, ok = data.(map[string]any)
					require.True(t, ok)
					return &User{UserID: userID, UserUUID: userUUID}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return []UserToken{{UserTokenUUID: tokenUUID}}, nil // only the current token
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
		assert.Contains(t, resp.Message, "Password has been reset successfully")
		require.NotNil(t, updateData)
		assert.False(t, updateData["force_password_change"].(bool))
		assert.Nil(t, updateData["temporary_password_expires_at"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with clientID and providerID", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectCommit()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive, Email: "test@test.com"}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return nil, nil
				},
			},
			ClientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, &clientID, &providerID)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success revoking other tokens", func(t *testing.T) {
		otherUUID := uuid.New()
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectCommit()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive, Email: "test@test.com"}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return []UserToken{
						{UserTokenUUID: tokenUUID},
						{UserTokenUUID: otherUUID},
					}, nil
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("token with nil ExpiresAt → not expired", func(t *testing.T) {
		// Token with nil ExpiresAt should pass expiry check
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		rows := sqlmock.NewRows(tokenColumns).AddRow(
			int64(1), tokenUUID, userID, shared.TokenTypePasswordReset,
			tok, nil, nil, false,
			nil, time.Now(), nil, // ExpiresAt is nil
		)
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).WillReturnRows(rows)
		mock.ExpectCommit()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive, Email: "test@test.com"}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return nil, nil
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// Session revocation must target the CANONICAL user_sessions store, not the
	// legacy user_tokens session rows. Those rows stopped being written when
	// sessions moved, so the old UPDATE matched nothing and a password reset
	// logged nobody out — silently, because updating zero rows is not an error.
	// This test fails if revocation is ever pointed back at the token repo.
	t.Run("session revocation goes through the canonical session store", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectCommit()

		sessionRevokedFor := int64(0)
		tokenRepoRevokeCalled := false
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return nil, nil
				},
				revokeAllSessionsByUserIDFn: func(_ int64) error {
					tokenRepoRevokeCalled = true
					return nil
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{
				revokeAllByUserIDFn: func(id int64, _ string) error {
					sessionRevokedFor = id
					return nil
				},
			},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, userID, sessionRevokedFor, "the canonical session store must be the revocation target")
		assert.False(t, tokenRepoRevokeCalled, "the legacy user_tokens session rows must not be used")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("session revocation error → rollback", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectRollback()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return nil, nil
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{ClientID: 1}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{
				revokeAllByUserIDFn: func(_ int64, _ string) error {
					return errors.New("revoke sessions failed")
				},
			},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "failed to revoke sessions on password reset")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("success with IdentityProvider on client", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
			WillReturnRows(validTokenRow(tok, userID, tokenUUID))
		mock.ExpectCommit()
		svc := NewResetPasswordService(ResetPasswordServiceDeps{
			DB: db,
			UserRepo: &mockUserRepo{
				findByIDFn: func(_ any, _ ...string) (*User, error) {
					return &User{UserID: userID, UserUUID: userUUID, TenantID: 5, Status: shared.StatusActive, Email: "test@test.com"}, nil
				},
			},
			UserTokenRepo: &mockUserTokenRepo{
				findByUserIDAndTokenTypeFn: func(_ int64, _ string) ([]UserToken, error) {
					return nil, nil
				},
			},
			ClientRepo: &mockClientRepo{
				findSystemFn: func() (*Client, error) {
					return &Client{
						ClientID: 1,
						IdentityProvider: &IdentityProvider{
							TenantID: 5,
						},
					}, nil
				},
			},
			SessionRepo: &mockUserSessionRepo{},
		})
		resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.True(t, resp.Success)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

}

// ---------------------------------------------------------------------------
// TestResetPasswordService_CheckPasswordHistoryError
// ---------------------------------------------------------------------------

func TestResetPasswordService_CheckPasswordHistoryError(t *testing.T) {
	tok := "some-token"
	userID := int64(42)
	tokenUUID := uuid.New()
	userUUID := uuid.New()

	db, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "user_tokens"`).
		WillReturnRows(validTokenRow(tok, userID, tokenUUID))
	mock.ExpectRollback()

	historyRepo := &mockPasswordHistoryRepo{
		findRecentHashesFn: func(_ int64, _ int) ([]string, error) {
			return nil, errors.New("history db error")
		},
	}
	svc := NewResetPasswordService(ResetPasswordServiceDeps{
		DB: db,
		UserRepo: &mockUserRepo{
			findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: userID, UserUUID: userUUID, Status: shared.StatusActive, Email: "test@test.com"}, nil
			},
		},
		UserTokenRepo: &mockUserTokenRepo{},
		ClientRepo: &mockClientRepo{
			findSystemFn: func() (*Client, error) {
				return &Client{ClientID: 1}, nil
			},
		},
		SecuritySettingRepo: &mockSecuritySettingRepo{
			findDefaultByTenantIDFn: func(int64) (*secpolicy.SecuritySetting, error) {
				return &secpolicy.SecuritySetting{
					PasswordConfig: datatypes.JSON([]byte(`{"min_length":8,"history_count":5}`)),
				}, nil
			},
		},
		PasswordHistoryRepo: historyRepo,
	})
	resp, err := svc.ResetPassword(context.Background(), tok, strongPassword, nil, nil)
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "history db error")
	assert.NoError(t, mock.ExpectationsWereMet())
}
