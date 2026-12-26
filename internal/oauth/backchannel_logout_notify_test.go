package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-021: the back-channel logout sender existed but nothing called it. A
// session's end now notifies the relying parties that session authenticated
// to, each with its own aud and per-client sub.
func TestBackchannelLogout_SessionEndedNotifiesItsRelyingParties(t *testing.T) {
	initTestJWTKeysService(t)
	got := make(chan string, 1)
	rp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got <- r.PostFormValue("logout_token")
	}))
	defer rp.Close()

	sid := uuid.New()
	n := NewBackchannelLogoutNotifier(
		fakeParticipants{bySession: []SessionParticipant{{ClientID: 10, UserID: 1, SessionUUID: sid}}},
		fakeLogoutClients{10: {ClientID: 10, Identifier: "rp-client", LogoutURI: rp.URL + "/logout"}},
		reachableIdentity())

	n.SessionEnded(context.Background(), sid)

	select {
	case token := <-got:
		claims, err := jwt.ValidateTokenWithContext(context.Background(), token)
		require.NoError(t, err)
		assert.Equal(t, "sub-1", claims["sub"])
		assert.Equal(t, sid.String(), claims["sid"])
		aud, _ := claims["aud"].(string)
		if aud == "" {
			auds, _ := claims["aud"].([]any)
			require.Len(t, auds, 1)
			aud, _ = auds[0].(string)
		}
		assert.Equal(t, "rp-client", aud)
	case <-time.After(5 * time.Second):
		t.Fatal("the relying party was never notified")
	}
}

// fakeParticipants answers the session's participants without a database.
type fakeParticipants struct {
	bySession, byUser []SessionParticipant
	err               error
}

func (f fakeParticipants) FindBySession(context.Context, uuid.UUID) ([]SessionParticipant, error) {
	return f.bySession, f.err
}

func (f fakeParticipants) FindByUser(context.Context, int64) ([]SessionParticipant, error) {
	return f.byUser, f.err
}

// fakeLogoutClients is the client domain: the registered logout clients by id,
// with the owner's rule that only those are returned.
type fakeLogoutClients map[int64]shared.ClientLogoutTarget

func (f fakeLogoutClients) BackchannelLogoutTargets(_ context.Context, ids []int64) ([]shared.ClientLogoutTarget, error) {
	var out []shared.ClientLogoutTarget
	for _, id := range ids {
		if c, ok := f[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

type failingLogoutClients struct{}

func (failingLogoutClients) BackchannelLogoutTargets(context.Context, []int64) ([]shared.ClientLogoutTarget, error) {
	return nil, errors.New("db down")
}

func TestBackchannelLogout_Targets(t *testing.T) {
	ctx := context.Background()
	sid := uuid.New()
	participants := []SessionParticipant{
		{ClientID: 10, UserID: 1, SessionUUID: sid},
		{ClientID: 10, UserID: 1, SessionUUID: uuid.New()},
		{ClientID: 20, UserID: 1, SessionUUID: sid},
		{ClientID: 30, UserID: 1, SessionUUID: sid},
	}

	t.Run("pairs each participant with its client, dropping clients that cannot be told", func(t *testing.T) {
		n := &backchannelLogoutNotifier{clients: fakeLogoutClients{
			10: {ClientID: 10, Identifier: "rp-a", LogoutURI: "https://a.example/logout"},
			20: {ClientID: 20, Identifier: "rp-b", LogoutURI: "https://b.example/logout"},
		}}
		got, err := n.targets(ctx, participants)
		require.NoError(t, err)
		require.Len(t, got, 3, "client 30 has no registration")
		assert.Equal(t, backchannelTarget{ClientID: 10, UserID: 1, SessionUUID: sid, Identifier: "rp-a", BackchannelLogoutURI: "https://a.example/logout"}, got[0])
		assert.Equal(t, int64(10), got[1].ClientID)
		assert.Equal(t, "rp-b", got[2].Identifier)
	})

	t.Run("no participants asks the client domain nothing", func(t *testing.T) {
		n := &backchannelLogoutNotifier{clients: failingLogoutClients{}}
		got, err := n.targets(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("no client reader notifies nobody", func(t *testing.T) {
		got, err := (&backchannelLogoutNotifier{}).targets(ctx, participants)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a failed client read is an error", func(t *testing.T) {
		_, err := (&backchannelLogoutNotifier{clients: failingLogoutClients{}}).targets(ctx, participants)
		assert.Error(t, err)
	})
}

// A failed participant or client read ends the notification quietly: the
// user's logout must not depend on it.
func TestBackchannelLogout_LookupFailureDeliversNothing(t *testing.T) {
	sid := uuid.New()
	for name, n := range map[string]*backchannelLogoutNotifier{
		"participants": {participants: fakeParticipants{err: errors.New("db down")}},
		"clients": {
			participants: fakeParticipants{bySession: []SessionParticipant{{ClientID: 1, SessionUUID: sid}}},
			clients:      failingLogoutClients{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.NotPanics(t, func() { n.SessionEnded(context.Background(), sid) })
		})
	}
	var nilNotifier *backchannelLogoutNotifier
	assert.NotPanics(t, func() { nilNotifier.UserSessionsEnded(context.Background(), 1) })
	assert.NotPanics(t, func() { (&backchannelLogoutNotifier{}).UserSessionsEnded(context.Background(), 1) })
}

func TestBackchannelLogout_UserSessionsEndedNotifiesEverySession(t *testing.T) {
	initTestJWTKeysService(t)
	got := make(chan string, 2)
	rp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got <- r.PostFormValue("logout_token")
	}))
	defer rp.Close()

	n := NewBackchannelLogoutNotifier(
		fakeParticipants{byUser: []SessionParticipant{
			{ClientID: 10, UserID: 1, SessionUUID: uuid.New()},
			{ClientID: 10, UserID: 1, SessionUUID: uuid.New()},
		}},
		fakeLogoutClients{10: {ClientID: 10, Identifier: "rp-client", LogoutURI: rp.URL + "/logout"}},
		reachableIdentity())
	n.UserSessionsEnded(context.Background(), 1)

	for i := 0; i < 2; i++ {
		select {
		case <-got:
		case <-time.After(5 * time.Second):
			t.Fatalf("session %d's relying party was never notified", i)
		}
	}
}

// PLT-056: the lookups run in the caller's transaction. Nobody is told when it
// rolls back, and a client the user has no identity for does not stop the rest.
func TestBackchannelLogout_ToldAfterCommitOnly(t *testing.T) {
	initTestJWTKeysService(t)
	got := make(chan string, 4)
	rp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got <- r.URL.Path }))
	defer rp.Close()
	n := NewBackchannelLogoutNotifier(
		fakeParticipants{byUser: []SessionParticipant{
			{ClientID: 10, UserID: 1, SessionUUID: uuid.New()},
			{ClientID: 20, UserID: 1, SessionUUID: uuid.New()},
			{ClientID: 30, UserID: 1, SessionUUID: uuid.New()},
		}},
		fakeLogoutClients{
			10: {ClientID: 10, Identifier: "rp-client", LogoutURI: rp.URL + "/told"},
			20: {ClientID: 20, Identifier: "no-identity", LogoutURI: rp.URL + "/no-identity"},
			30: {ClientID: 30, Identifier: "bad-uri", LogoutURI: "ftp://rp.example.com/logout"},
		},
		&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, clientID int64) (*UserIdentity, error) {
			if clientID == 20 {
				return nil, errors.New("no identity")
			}
			return &UserIdentity{Sub: "sub-1"}, nil
		}})
	db, mock := newMockDB(t)
	run := func(result error) {
		mock.ExpectBegin()
		if result != nil {
			mock.ExpectRollback()
		} else {
			mock.ExpectCommit()
		}
		require.ErrorIs(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
			n.UserSessionsEnded(ctx, 1)
			select {
			case path := <-got:
				t.Errorf("%s was told before the commit", path)
			case <-time.After(50 * time.Millisecond):
			}
			return result
		}), result)
	}

	run(errors.New("rolled back"))
	select {
	case path := <-got:
		t.Fatalf("%s was told about a change that was rolled back", path)
	case <-time.After(100 * time.Millisecond):
	}

	run(nil)
	select {
	case path := <-got:
		assert.Equal(t, "/told", path)
	case <-time.After(5 * time.Second):
		t.Fatal("the relying party was never told")
	}
	assert.Empty(t, got)
}
