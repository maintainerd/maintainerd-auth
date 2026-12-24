package authn

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionRecordService_ResolveSessionAuthContext(t *testing.T) {
	sessionUUID := uuid.New()
	authTime := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	revokedAt := authTime.Add(time.Hour)

	t.Run("nil uuid reads nothing", func(t *testing.T) {
		repo := &mockUserSessionRepo{findByUUIDFn: func(any) (*UserSession, error) {
			t.Fatal("no read expected")
			return nil, nil
		}}
		got, err := NewSessionRecordService(repo).ResolveSessionAuthContext(context.Background(), uuid.Nil)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
	t.Run("live session gives its facts", func(t *testing.T) {
		repo := &mockUserSessionRepo{findByUUIDFn: func(id any) (*UserSession, error) {
			assert.Equal(t, sessionUUID, id)
			return &UserSession{ACR: "2", AMR: pq.StringArray{"pwd", "otp"}, AuthTime: authTime}, nil
		}}
		got, err := NewSessionRecordService(repo).ResolveSessionAuthContext(context.Background(), sessionUUID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "2", got.ACR)
		assert.Equal(t, []string{"pwd", "otp"}, got.AMR)
		assert.Equal(t, authTime, got.AuthTime)
	})
	t.Run("a revoked session is no session", func(t *testing.T) {
		repo := &mockUserSessionRepo{findByUUIDFn: func(any) (*UserSession, error) {
			return &UserSession{ACR: "2", AuthTime: authTime, RevokedAt: &revokedAt}, nil
		}}
		got, err := NewSessionRecordService(repo).ResolveSessionAuthContext(context.Background(), sessionUUID)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
	t.Run("no such session is nil", func(t *testing.T) {
		got, err := NewSessionRecordService(&mockUserSessionRepo{}).ResolveSessionAuthContext(context.Background(), sessionUUID)
		require.NoError(t, err)
		assert.Nil(t, got)
	})
	t.Run("read error is returned", func(t *testing.T) {
		repo := &mockUserSessionRepo{findByUUIDFn: func(any) (*UserSession, error) { return nil, assert.AnError }}
		got, err := NewSessionRecordService(repo).ResolveSessionAuthContext(context.Background(), sessionUUID)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, got)
	})
}

func TestSessionRecordService_EndSessions(t *testing.T) {
	sessionUUID := uuid.New()
	live := func(int64, uuid.UUID) (*UserSession, error) { return &UserSession{}, nil }

	t.Run("one live session", func(t *testing.T) {
		var found, revoked []any
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(id int64, uid uuid.UUID) (*UserSession, error) {
				found = []any{id, uid}
				return &UserSession{}, nil
			},
			revokeByUUIDFn: func(id int64, uid uuid.UUID, reason string) error {
				revoked = []any{id, uid, reason}
				return assert.AnError
			},
			revokeAllByUserIDFn: func(int64, string) error { t.Fatal("must not end every session"); return nil },
		}
		err := NewSessionRecordService(repo).EndSessions(context.Background(), 7, &sessionUUID, "logout")
		require.ErrorIs(t, err, assert.AnError)
		assert.Equal(t, []any{int64(7), sessionUUID}, found)
		assert.Equal(t, []any{int64(7), sessionUUID, "logout"}, revoked)
	})
	t.Run("an already revoked or unknown session is left as it is", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			revokeByUUIDFn: func(int64, uuid.UUID, string) error { t.Fatal("must not revoke again"); return nil },
		}
		require.NoError(t, NewSessionRecordService(repo).EndSessions(context.Background(), 7, &sessionUUID, "logout"))
	})
	t.Run("a failed lookup is returned", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) { return nil, assert.AnError },
			revokeByUUIDFn:     func(int64, uuid.UUID, string) error { t.Fatal("must not revoke"); return nil },
		}
		require.ErrorIs(t, NewSessionRecordService(repo).EndSessions(context.Background(), 7, &sessionUUID, "logout"), assert.AnError)
	})
	t.Run("every session", func(t *testing.T) {
		var gotUser int64
		var gotReason string
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn:  live,
			revokeAllByUserIDFn: func(id int64, reason string) error { gotUser, gotReason = id, reason; return nil },
			revokeByUUIDFn:      func(int64, uuid.UUID, string) error { t.Fatal("must not end one session"); return nil },
		}
		require.NoError(t, NewSessionRecordService(repo).EndSessions(context.Background(), 7, nil, "logout"))
		assert.Equal(t, int64(7), gotUser)
		assert.Equal(t, "logout", gotReason)
	})
}

func TestSessionRecordService_FindBrokeredSessions(t *testing.T) {
	sessionUUID := uuid.New()
	t.Run("the live brokered rows become refs", func(t *testing.T) {
		repo := &mockUserSessionRepo{findLiveBrokeredFn: func(tenantID, idpID int64, sid string, userID int64) ([]UserSession, error) {
			assert.Equal(t, []any{int64(1), int64(2), "upstream-sid", int64(0)}, []any{tenantID, idpID, sid, userID})
			return []UserSession{{UserID: 30, UserSessionUUID: sessionUUID}}, nil
		}}
		got, err := NewSessionRecordService(repo).FindBrokeredSessions(context.Background(), 1, 2, "upstream-sid", 0)
		require.NoError(t, err)
		assert.Equal(t, []shared.SessionRef{{UserID: 30, SessionUUID: sessionUUID}}, got)
	})
	t.Run("a read error is returned", func(t *testing.T) {
		repo := &mockUserSessionRepo{findLiveBrokeredFn: func(int64, int64, string, int64) ([]UserSession, error) {
			return nil, assert.AnError
		}}
		got, err := NewSessionRecordService(repo).FindBrokeredSessions(context.Background(), 1, 2, "", 30)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, got)
	})
}

func TestSessionRecordService_EraseSessions(t *testing.T) {
	t.Run("erases every session of the user with the user-revoke reason", func(t *testing.T) {
		var gotUser int64
		var gotReason string
		repo := &mockUserSessionRepo{eraseByUserIDFn: func(id int64, reason string) error { gotUser, gotReason = id, reason; return nil }}
		require.NoError(t, NewSessionRecordService(repo).EraseSessions(context.Background(), 7))
		assert.Equal(t, int64(7), gotUser)
		assert.Equal(t, shared.SessionRevokeUserRevoke, gotReason)
	})
	t.Run("a failure is returned", func(t *testing.T) {
		repo := &mockUserSessionRepo{eraseByUserIDFn: func(int64, string) error { return assert.AnError }}
		require.ErrorIs(t, NewSessionRecordService(repo).EraseSessions(context.Background(), 7), assert.AnError)
	})
}
