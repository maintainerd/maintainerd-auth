package authn

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/secpolicy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUserSessionRepo struct {
	findActiveByUserIDFn func(int64) ([]UserSession, error)
	findActiveByUUIDFn   func(int64, uuid.UUID) (*UserSession, error)
	countActiveFn        func(int64) (int64, error)
	createFn             func(*UserSession) error
	touchFn              func(int64, time.Time) error
	revokeByUUIDFn       func(int64, uuid.UUID, string) error
	revokeAllByUserIDFn  func(int64, string) error
	eraseByUserIDFn      func(int64, string) error
	revokeAllExceptFn    func(int64, uuid.UUID, string) error
	findByUUIDFn         func(any) (*UserSession, error)
	findLiveBrokeredFn   func(tenantID, idpID int64, idpSessionID string, userID int64) ([]UserSession, error)
}

func (m *mockUserSessionRepo) Elevate(context.Context, int64, uuid.UUID, string, time.Time, []string) error {
	return nil
}

func (m *mockUserSessionRepo) FindLiveBrokered(_ context.Context, tenantID, idpID int64, idpSessionID string, userID int64) ([]UserSession, error) {
	if m.findLiveBrokeredFn != nil {
		return m.findLiveBrokeredFn(tenantID, idpID, idpSessionID, userID)
	}
	return nil, nil
}

func (m *mockUserSessionRepo) FindByUUID(_ context.Context, uid any, _ ...string) (*UserSession, error) {
	if m.findByUUIDFn != nil {
		return m.findByUUIDFn(uid)
	}
	return nil, nil
}

func (m *mockUserSessionRepo) RevokeAllExceptUUID(_ context.Context, id int64, keep uuid.UUID, reason string) error {
	if m.revokeAllExceptFn != nil {
		return m.revokeAllExceptFn(id, keep, reason)
	}
	return nil
}

func (m *mockUserSessionRepo) FindActiveByUserID(_ context.Context, id int64) ([]UserSession, error) {
	if m.findActiveByUserIDFn != nil {
		return m.findActiveByUserIDFn(id)
	}
	return nil, nil
}
func (m *mockUserSessionRepo) FindActiveByUUID(_ context.Context, id int64, uid uuid.UUID) (*UserSession, error) {
	if m.findActiveByUUIDFn != nil {
		return m.findActiveByUUIDFn(id, uid)
	}
	return nil, nil
}
func (m *mockUserSessionRepo) CountActive(_ context.Context, id int64) (int64, error) {
	if m.countActiveFn != nil {
		return m.countActiveFn(id)
	}
	return 0, nil
}
func (m *mockUserSessionRepo) Create(_ context.Context, s *UserSession) error {
	if m.createFn != nil {
		return m.createFn(s)
	}
	return nil
}
func (m *mockUserSessionRepo) Touch(_ context.Context, id int64, now time.Time) error {
	if m.touchFn != nil {
		return m.touchFn(id, now)
	}
	return nil
}
func (m *mockUserSessionRepo) RevokeByUUID(_ context.Context, id int64, uid uuid.UUID, reason string) error {
	if m.revokeByUUIDFn != nil {
		return m.revokeByUUIDFn(id, uid, reason)
	}
	return nil
}
func (m *mockUserSessionRepo) EraseByUserID(_ context.Context, id int64, reason string) error {
	if m.eraseByUserIDFn != nil {
		return m.eraseByUserIDFn(id, reason)
	}
	return nil
}
func (m *mockUserSessionRepo) RevokeAllByUserID(_ context.Context, id int64, reason string) error {
	if m.revokeAllByUserIDFn != nil {
		return m.revokeAllByUserIDFn(id, reason)
	}
	return nil
}
func (m *mockUserSessionRepo) DeleteExpired(_ context.Context) (int64, error) {
	return 0, nil
}

func TestNewSessionService(t *testing.T) {
	svc := NewSessionService(nil, &mockUserSessionRepo{})
	assert.NotNil(t, svc)
}

func TestSessionService_ListSessions(t *testing.T) {
	sessionUUID := uuid.New()
	now := time.Now()

	t.Run("success with sessions", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return []UserSession{
					{UserSessionUUID: sessionUUID, CreatedAt: now},
				}, nil
			},
		}
		svc := NewSessionService(nil, repo)
		result, err := svc.ListSessions(context.Background(), 1)
		require.NoError(t, err)
		require.Len(t, result, 1)
		assert.Equal(t, sessionUUID.String(), result[0].SessionID)
	})

	t.Run("empty list", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return []UserSession{}, nil
			},
		}
		svc := NewSessionService(nil, repo)
		result, err := svc.ListSessions(context.Background(), 1)
		require.NoError(t, err)
		assert.Empty(t, result)
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return nil, errors.New("db error")
			},
		}
		svc := NewSessionService(nil, repo)
		result, err := svc.ListSessions(context.Background(), 1)
		require.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestSessionService_RevokeSession(t *testing.T) {
	sessionUUID := uuid.New()

	t.Run("success", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{UserSessionUUID: sessionUUID}, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.RevokeSession(context.Background(), 1, sessionUUID)
		require.NoError(t, err)
	})

	t.Run("session not found", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return nil, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.RevokeSession(context.Background(), 1, sessionUUID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("lookup error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return nil, errors.New("db error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.RevokeSession(context.Background(), 1, sessionUUID)
		require.Error(t, err)
	})

	t.Run("revoke error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{}, nil
			},
			revokeByUUIDFn: func(int64, uuid.UUID, string) error {
				return errors.New("revoke error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.RevokeSession(context.Background(), 1, sessionUUID)
		require.Error(t, err)
	})
}

func TestSessionService_RevokeAllSessions(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := &mockUserSessionRepo{}
		svc := NewSessionService(nil, repo)
		err := svc.RevokeAllSessions(context.Background(), 1, "logout")
		require.NoError(t, err)
	})

	t.Run("error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			revokeAllByUserIDFn: func(int64, string) error {
				return errors.New("revoke error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.RevokeAllSessions(context.Background(), 1, "logout")
		require.Error(t, err)
	})
}

func TestSessionService_CreateSession(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			createFn: func(s *UserSession) error {
				s.UserSessionUUID = uuid.New()
				return nil
			},
		}
		svc := NewSessionService(nil, repo)
		result, err := svc.CreateSession(context.Background(), 1, 1, "192.168.1.1", "UA/1.0")
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, int64(1), result.UserID)
	})

	t.Run("create error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			createFn: func(*UserSession) error {
				return errors.New("db error")
			},
		}
		svc := NewSessionService(nil, repo)
		result, err := svc.CreateSession(context.Background(), 1, 1, "", "")
		require.Error(t, err)
		assert.Nil(t, result)
	})

	t.Run("uses policy idle and absolute timeouts", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			createFn: func(s *UserSession) error {
				s.UserSessionUUID = uuid.New()
				require.Equal(t, 600, s.IdleTimeoutSeconds)
				assert.WithinDuration(t, time.Now().Add(2*time.Hour), s.ExpiresAt, 5*time.Second)
				return nil
			},
		}
		svc := NewSessionService(nil, repo).(*sessionService)
		result, err := svc.CreateSessionWithPolicy(context.Background(), 1, 1, "", "", secpolicy.EffectiveSessionPolicy{
			IdleTimeoutSeconds:     600,
			AbsoluteTimeoutSeconds: 7200,
		}, SessionAttributes{})
		require.NoError(t, err)
		assert.NotNil(t, result)
	})
}

func TestSessionService_EnforceConcurrentLimit(t *testing.T) {
	userUUID := uuid.New()
	sessionUUID := uuid.New()

	t.Run("under limit", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 2, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.EnforceConcurrentLimit(context.Background(), userUUID, 1)
		require.NoError(t, err)
	})

	t.Run("policy limit of zero is unlimited", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 99, nil
			},
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				t.Fatal("must not evict when policy allows unlimited sessions")
				return nil, nil
			},
		}
		svc := NewSessionService(nil, repo).(*sessionService)
		err := svc.EnforceConcurrentLimitWithPolicy(context.Background(), userUUID, 1, secpolicy.EffectiveSessionPolicy{MaxConcurrentSessions: 0})
		require.NoError(t, err)
	})

	t.Run("policy evicts at custom limit", func(t *testing.T) {
		var revoked bool
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 1, nil
			},
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return []UserSession{{UserSessionUUID: sessionUUID}}, nil
			},
			revokeByUUIDFn: func(int64, uuid.UUID, string) error {
				revoked = true
				return nil
			},
		}
		svc := NewSessionService(nil, repo).(*sessionService)
		err := svc.EnforceConcurrentLimitWithPolicy(context.Background(), userUUID, 1, secpolicy.EffectiveSessionPolicy{MaxConcurrentSessions: 1})
		require.NoError(t, err)
		assert.True(t, revoked)
	})

	t.Run("count error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 0, errors.New("db error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.EnforceConcurrentLimit(context.Background(), userUUID, 1)
		require.Error(t, err)
	})

	t.Run("evicts oldest when at limit", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 5, nil
			},
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return []UserSession{
					{UserSessionUUID: sessionUUID},
				}, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.EnforceConcurrentLimit(context.Background(), userUUID, 1)
		require.NoError(t, err)
	})

	t.Run("find sessions for eviction error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 5, nil
			},
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return nil, errors.New("db error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.EnforceConcurrentLimit(context.Background(), userUUID, 1)
		require.Error(t, err)
	})

	t.Run("eviction error during revoke", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 5, nil
			},
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return []UserSession{
					{UserSessionUUID: sessionUUID},
				}, nil
			},
			revokeByUUIDFn: func(int64, uuid.UUID, string) error {
				return errors.New("revoke error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.EnforceConcurrentLimit(context.Background(), userUUID, 1)
		require.Error(t, err)
	})

	t.Run("no sessions to evict", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			countActiveFn: func(int64) (int64, error) {
				return 5, nil
			},
			findActiveByUserIDFn: func(int64) ([]UserSession, error) {
				return []UserSession{}, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.EnforceConcurrentLimit(context.Background(), userUUID, 1)
		require.NoError(t, err)
	})

	// Regression for two bugs: (1) the cap never converged because exactly one
	// session was revoked per login while the caller adds one back; (2) eviction
	// took sessions[0] from a newest-first list, so it killed the FRESHEST
	// session and kept stale ones. A user 6-over a limit of 3 must have the 4
	// oldest revoked (leaving 2, so the incoming login lands at exactly 3), and
	// the survivors must be the newest.
	t.Run("converges to the cap by evicting the oldest sessions", func(t *testing.T) {
		base := time.Now()
		// Built newest-first, mirroring FindActiveByUserID's ORDER BY created_at DESC.
		sessions := make([]UserSession, 6)
		for i := 0; i < 6; i++ {
			sessions[i] = UserSession{
				UserSessionUUID: uuid.New(),
				CreatedAt:       base.Add(time.Duration(-i) * time.Minute), // i=0 newest, i=5 oldest
			}
		}
		oldestFour := map[uuid.UUID]bool{
			sessions[5].UserSessionUUID: true,
			sessions[4].UserSessionUUID: true,
			sessions[3].UserSessionUUID: true,
			sessions[2].UserSessionUUID: true,
		}
		newestTwo := map[uuid.UUID]bool{
			sessions[1].UserSessionUUID: true,
			sessions[0].UserSessionUUID: true,
		}

		var revoked []uuid.UUID
		repo := &mockUserSessionRepo{
			countActiveFn:        func(int64) (int64, error) { return 6, nil },
			findActiveByUserIDFn: func(int64) ([]UserSession, error) { return sessions, nil },
			revokeByUUIDFn: func(_ int64, id uuid.UUID, reason string) error {
				assert.Equal(t, "concurrent_limit", reason)
				revoked = append(revoked, id)
				return nil
			},
		}
		svc := NewSessionService(nil, repo).(*sessionService)
		err := svc.EnforceConcurrentLimitWithPolicy(context.Background(), userUUID, 1,
			secpolicy.EffectiveSessionPolicy{MaxConcurrentSessions: 3})
		require.NoError(t, err)

		require.Len(t, revoked, 4, "must revoke count-max+1 = 6-3+1 = 4 to make room for the new session")
		for _, id := range revoked {
			assert.True(t, oldestFour[id], "only the oldest sessions may be revoked")
			assert.False(t, newestTwo[id], "the newest sessions must survive")
		}
	})
}

func TestSessionService_ValidateAndTouch(t *testing.T) {
	sessionUUID := uuid.New()

	t.Run("success", func(t *testing.T) {
		now := time.Now()
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{
					UserSessionUUID:    sessionUUID,
					UserSessionID:      1,
					ExpiresAt:          now.Add(time.Hour),
					LastActiveAt:       now,
					IdleTimeoutSeconds: 3600,
				}, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.ValidateAndTouch(context.Background(), sessionUUID, 1)
		require.NoError(t, err)
	})

	t.Run("session not found", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return nil, nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.ValidateAndTouch(context.Background(), sessionUUID, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "revoked")
	})

	t.Run("lookup error", func(t *testing.T) {
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return nil, errors.New("db error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.ValidateAndTouch(context.Background(), sessionUUID, 1)
		require.Error(t, err)
	})

	t.Run("absolute expiry revokes and returns unauthorized", func(t *testing.T) {
		expiredAt := time.Now().Add(-time.Minute)
		revoked := false
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{UserSessionUUID: sessionUUID, ExpiresAt: expiredAt}, nil
			},
			revokeByUUIDFn: func(int64, uuid.UUID, string) error {
				revoked = true
				return nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.ValidateAndTouch(context.Background(), sessionUUID, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expired")
		assert.True(t, revoked)
	})

	t.Run("idle expiry revokes and returns unauthorized", func(t *testing.T) {
		lastActive := time.Now().Add(-time.Hour)
		idleTimeout := 60
		revoked := false
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{
					UserSessionUUID:    sessionUUID,
					LastActiveAt:       lastActive,
					IdleTimeoutSeconds: idleTimeout,
				}, nil
			},
			revokeByUUIDFn: func(int64, uuid.UUID, string) error {
				revoked = true
				return nil
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.ValidateAndTouch(context.Background(), sessionUUID, 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "inactivity")
		assert.True(t, revoked)
	})

	t.Run("touch error is non fatal", func(t *testing.T) {
		var touched int64
		now := time.Now()
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{
					UserSessionUUID:    sessionUUID,
					UserSessionID:      42,
					ExpiresAt:          now.Add(time.Hour),
					LastActiveAt:       now.Add(-2 * time.Minute),
					IdleTimeoutSeconds: 3600,
				}, nil
			},
			touchFn: func(id int64, _ time.Time) error {
				touched = id
				return errors.New("touch error")
			},
		}
		svc := NewSessionService(nil, repo)
		err := svc.ValidateAndTouch(context.Background(), sessionUUID, 1)
		require.NoError(t, err)
		assert.Equal(t, int64(42), touched)
	})
	t.Run("recently active session is not rewritten", func(t *testing.T) {
		touches := 0
		now := time.Now()
		repo := &mockUserSessionRepo{
			findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
				return &UserSession{
					UserSessionUUID:    sessionUUID,
					UserSessionID:      42,
					ExpiresAt:          now.Add(time.Hour),
					LastActiveAt:       now.Add(-10 * time.Second),
					IdleTimeoutSeconds: 3600,
				}, nil
			},
			touchFn: func(int64, time.Time) error { touches++; return nil },
		}
		svc := NewSessionService(nil, repo)
		require.NoError(t, svc.ValidateAndTouch(context.Background(), sessionUUID, 1))
		assert.Equal(t, 0, touches, "a session touched 10 s ago must not be written again (DAT-011)")
	})

	t.Run("a token grant gets the login's facts from the same read", func(t *testing.T) {
		reads, now := 0, time.Now()
		repo := &mockUserSessionRepo{findActiveByUUIDFn: func(int64, uuid.UUID) (*UserSession, error) {
			reads++
			return &UserSession{
				UserSessionUUID: sessionUUID, ExpiresAt: now.Add(time.Hour), LastActiveAt: now,
				IdleTimeoutSeconds: 3600, ACR: "2", AMR: []string{"webauthn"}, AuthTime: now.Add(-time.Hour),
			}, nil
		}}

		facts, err := NewSessionService(nil, repo).ValidateForToken(context.Background(), sessionUUID, 1)

		require.NoError(t, err)
		assert.Equal(t, &shared.SessionAuthContext{ACR: "2", AMR: []string{"webauthn"}, AuthTime: now.Add(-time.Hour)}, facts)
		assert.Equal(t, 1, reads, "one read validates the session and answers the token claims (DAT-028)")
	})

	t.Run("touch interval is capped by half the idle timeout", func(t *testing.T) {
		assert.Equal(t, time.Minute, sessionTouchInterval(3600))
		assert.Equal(t, 15*time.Second, sessionTouchInterval(30))
	})
}
