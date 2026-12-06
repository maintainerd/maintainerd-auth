package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
)

// listingSessionService is authn.SessionService with only ListSessions
// implemented; the lister calls nothing else.
type listingSessionService struct {
	authn.SessionService
	sessions []*authn.SessionDataResult
	err      error
}

func (s listingSessionService) ListSessions(context.Context, int64) ([]*authn.SessionDataResult, error) {
	return s.sessions, s.err
}

func TestUserSessionLister_ListSessions(t *testing.T) {
	t.Run("copies each session into user's result type", func(t *testing.T) {
		ip, ua := "203.0.113.7", "agent"
		last, exp, created := time.Unix(100, 0), time.Unix(200, 0), time.Unix(50, 0)
		got, err := userSessionLister{sessionService: listingSessionService{sessions: []*authn.SessionDataResult{{
			SessionID: "s1", IPAddress: &ip, UserAgent: &ua, LastActiveAt: &last, ExpiresAt: &exp, CreatedAt: created,
		}}}}.ListSessions(context.Background(), 7)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "s1", got[0].SessionID)
		assert.Equal(t, &ip, got[0].IPAddress)
		assert.Equal(t, &ua, got[0].UserAgent)
		assert.Equal(t, &last, got[0].LastUsedAt)
		assert.Equal(t, &exp, got[0].ExpiresAt)
		assert.Equal(t, &exp, got[0].AbsoluteExpiresAt)
		assert.Equal(t, created, got[0].CreatedAt)
	})

	t.Run("passes the session service's error through", func(t *testing.T) {
		boom := errors.New("sessions unavailable")
		got, err := userSessionLister{sessionService: listingSessionService{err: boom}}.ListSessions(context.Background(), 7)
		require.ErrorIs(t, err, boom)
		assert.Nil(t, got)
	})
}
