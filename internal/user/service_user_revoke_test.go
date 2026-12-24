package user

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Sessions end through authn and refresh tokens through oauth, both on the
// transaction in ctx; the legacy user_tokens rows are the user domain's own.
func TestUserService_RevokeLiveCredentials(t *testing.T) {
	newSvc := func(t *testing.T, revoker *recordingCredentialRevoker) (*userService, sqlmock.Sqlmock) {
		db, mock := newMockGormDB(t)
		return &userService{db: db, sessions: revoker, refreshTokens: revoker}, mock
	}

	t.Run("ends sessions, refresh tokens and session tokens", func(t *testing.T) {
		revoker := &recordingCredentialRevoker{}
		svc, mock := newSvc(t, revoker)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens" SET "is_revoked"=\$1,"updated_at"=\$2 WHERE user_id = \$3 AND token_type = \$4 AND is_revoked = false`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		require.NoError(t, svc.revokeLiveCredentials(context.Background(), 7, shared.SessionRevokeAdmin))
		assert.Equal(t, []string{"7:" + shared.SessionRevokeAdmin}, revoker.ended)
		assert.Equal(t, []int64{7}, revoker.refreshRevoked)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("a failed session revoke stops there", func(t *testing.T) {
		revoker := &recordingCredentialRevoker{sessionErr: errors.New("boom")}
		svc, mock := newSvc(t, revoker)
		require.ErrorContains(t, svc.revokeLiveCredentials(context.Background(), 7, shared.SessionRevokeAdmin), "failed to revoke sessions")
		assert.Empty(t, revoker.refreshRevoked)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("a failed refresh revoke stops there", func(t *testing.T) {
		revoker := &recordingCredentialRevoker{refreshErr: errors.New("boom")}
		svc, mock := newSvc(t, revoker)
		require.ErrorContains(t, svc.revokeLiveCredentials(context.Background(), 7, shared.SessionRevokeAdmin), "failed to revoke refresh tokens")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("a failed session-token revoke is returned", func(t *testing.T) {
		svc, mock := newSvc(t, &recordingCredentialRevoker{})
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "user_tokens"`).WillReturnError(errors.New("boom"))
		mock.ExpectRollback()
		require.ErrorContains(t, svc.revokeLiveCredentials(context.Background(), 7, shared.SessionRevokeAdmin), "failed to revoke session tokens")
	})
}

func TestNewUserService_RequiresTheCredentialRevokers(t *testing.T) {
	revoker := &recordingCredentialRevoker{}
	_, err := NewUserService(UserServiceDeps{Audit: discardAudit(), RefreshTokens: revoker})
	require.Error(t, err)
	_, err = NewUserService(UserServiceDeps{Audit: discardAudit(), Sessions: revoker})
	require.Error(t, err)
	_, err = NewUserService(UserServiceDeps{Audit: discardAudit(), Sessions: revoker, RefreshTokens: revoker})
	require.Error(t, err)
	_, err = NewUserService(UserServiceDeps{Audit: discardAudit(), Sessions: revoker, RefreshTokens: revoker, Factors: revoker})
	require.NoError(t, err)
}

// Deleting a user ends their sessions (reason user_deleted) and refresh tokens
// inside the delete transaction; either failure rolls the delete back.
func TestUserService_DeleteByUUID_RevokesCredentials(t *testing.T) {
	targetUUID, deleterUUID := uuid.New(), uuid.New()
	run := func(t *testing.T, revoker *recordingCredentialRevoker, fails bool) error {
		ur, ui, urr, rr, tr, idp, cr := defaultMocks()
		calls := 0
		ur.findByUUIDFn = func(_ any, _ ...string) (*User, error) {
			calls++
			if calls == 1 {
				return &User{UserID: 5, UserIdentities: []UserIdentity{{TenantID: 1, Tenant: &Tenant{TenantID: 1}}}}, nil
			}
			return userWithAccess(2, 1), nil
		}
		_, mock, svc := fullUserSvcWithMock(t, ur, ui, urr, rr, tr, idp, cr)
		svc.(*userService).sessions = revoker
		svc.(*userService).refreshTokens = revoker
		mock.ExpectQuery(`SELECT .+ FROM "tenant_members"`).WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "is_system"}))
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM user_identities`).WillReturnResult(sqlmock.NewResult(0, 1))
		if fails {
			mock.ExpectRollback()
		} else {
			mock.ExpectCommit()
		}
		_, err := svc.DeleteByUUID(context.Background(), targetUUID, 1, deleterUUID)
		assert.NoError(t, mock.ExpectationsWereMet())
		return err
	}

	t.Run("both are revoked", func(t *testing.T) {
		revoker := &recordingCredentialRevoker{}
		require.NoError(t, run(t, revoker, false))
		assert.Equal(t, []string{"5:" + shared.SessionRevokeUserDeleted}, revoker.ended)
		assert.Equal(t, []int64{5}, revoker.refreshRevoked)
	})
	t.Run("a failed session revoke rolls back", func(t *testing.T) {
		revoker := &recordingCredentialRevoker{sessionErr: errors.New("boom")}
		require.ErrorContains(t, run(t, revoker, true), "revoke user sessions")
		assert.Empty(t, revoker.refreshRevoked)
	})
	t.Run("a failed refresh revoke rolls back", func(t *testing.T) {
		revoker := &recordingCredentialRevoker{refreshErr: errors.New("boom")}
		require.ErrorContains(t, run(t, revoker, true), "revoke user refresh tokens")
	})
}
