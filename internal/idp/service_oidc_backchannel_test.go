package idp

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubUpstreamJWT replaces the provider-key verification with fixed claims.
func stubUpstreamJWT(t *testing.T, claims map[string]any) {
	t.Helper()
	orig := idpVerifyUpstreamJWT
	idpVerifyUpstreamJWT = func(_ *federationService, _ context.Context, _, _, _ string) (map[string]any, error) {
		return claims, nil
	}
	t.Cleanup(func() { idpVerifyUpstreamJWT = orig })
}

func upstreamLogoutClaims() map[string]any {
	return map[string]any{
		"iss":    "https://accounts.example.com",
		"sub":    "external-sub",
		"sid":    "upstream-sid",
		"jti":    uuid.NewString(),
		"iat":    float64(time.Now().Unix()),
		"events": map[string]any{jwtlib.BackchannelLogoutEventURI: map[string]any{}},
	}
}

// fakeBrokeredSessions records the one FindBrokeredSessions call it answers.
type fakeBrokeredSessions struct {
	refs  []shared.SessionRef
	err   error
	calls [][]any
}

func (f *fakeBrokeredSessions) FindBrokeredSessions(_ context.Context, tenantID, idpID int64, idpSessionID string, userID int64) ([]shared.SessionRef, error) {
	f.calls = append(f.calls, []any{tenantID, idpID, idpSessionID, userID})
	return f.refs, f.err
}

// TOK-015: an upstream OpenID provider's logout token, verified with that
// provider's keys, ends the sessions brokered from its session.
func TestFederationService_HandleOIDCBackchannelLogout(t *testing.T) {
	sessionUUID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	newSvc := func(t *testing.T) (*federationService, *mockSessionService, *fakeBrokeredSessions) {
		sessions := &mockSessionService{}
		finder := &fakeBrokeredSessions{refs: []shared.SessionRef{{UserID: 30, SessionUUID: sessionUUID}}}
		return &federationService{
			samlStore:        newFakeSAMLStore(),
			sessionService:   sessions,
			brokeredSessions: finder,
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			idpRepo: &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) {
				return activeOIDCProvider("idp-1"), nil
			}},
		}, sessions, finder
	}
	withoutSID := func() map[string]any {
		claims := upstreamLogoutClaims()
		delete(claims, "sid")
		return claims
	}

	t.Run("sid ends the sessions brokered from that upstream session", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, sessions, finder := newSvc(t)
		require.NoError(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
		assert.Equal(t, [][]any{{int64(1), int64(1), "upstream-sid", int64(0)}}, finder.calls)
		assert.Equal(t, []uuid.UUID{sessionUUID}, sessions.revokedSessions)
	})

	t.Run("sub alone ends every session of the linked user", func(t *testing.T) {
		stubUpstreamJWT(t, withoutSID())
		svc, sessions, finder := newSvc(t)
		svc.userIdentityRepo = &mockFederationUserIdentityRepo{findByIDPAndSubFn: func(tenantID, idpID int64, sub string) (*UserIdentity, error) {
			assert.Equal(t, []any{int64(1), int64(1), "external-sub"}, []any{tenantID, idpID, sub})
			return &UserIdentity{UserID: 30}, nil
		}}
		require.NoError(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
		assert.Equal(t, [][]any{{int64(1), int64(1), "", int64(30)}}, finder.calls)
		assert.Equal(t, []uuid.UUID{sessionUUID}, sessions.revokedSessions)
	})

	t.Run("sub with no linked identity ends nothing", func(t *testing.T) {
		stubUpstreamJWT(t, withoutSID())
		svc, sessions, finder := newSvc(t)
		require.NoError(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
		assert.Empty(t, finder.calls)
		assert.Empty(t, sessions.revokedSessions)
	})

	t.Run("a failed identity lookup is an internal error", func(t *testing.T) {
		stubUpstreamJWT(t, withoutSID())
		svc, _, finder := newSvc(t)
		svc.userIdentityRepo = &mockFederationUserIdentityRepo{findByIDPAndSubFn: func(int64, int64, string) (*UserIdentity, error) {
			return nil, assert.AnError
		}}
		require.ErrorContains(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"), "identity lookup failed")
		assert.Empty(t, finder.calls)
	})

	t.Run("a failed session lookup is an internal error", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, sessions, finder := newSvc(t)
		finder.err = assert.AnError
		require.ErrorContains(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"), "session lookup failed")
		assert.Empty(t, sessions.revokedSessions)
	})

	t.Run("no session finder fails closed", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, _, _ := newSvc(t)
		svc.brokeredSessions = nil
		require.ErrorContains(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"), "session lookup not configured")
	})

	t.Run("no session service fails closed", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, _, _ := newSvc(t)
		svc.sessionService = nil
		require.ErrorContains(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"), "session service not configured")
	})

	t.Run("a session ended concurrently is already done", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, sessions, _ := newSvc(t)
		sessions.revokeSessionErr = apperror.NewNotFound("session")
		require.NoError(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
	})

	t.Run("a failed revocation is an internal error", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, sessions, _ := newSvc(t)
		sessions.revokeSessionErr = assert.AnError
		require.ErrorContains(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"), "session revocation failed")
	})

	t.Run("a replayed token is refused", func(t *testing.T) {
		claims := upstreamLogoutClaims()
		stubUpstreamJWT(t, claims)
		svc, _, _ := newSvc(t)
		require.NoError(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
		require.Error(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
	})

	for name, mutate := range map[string]func(map[string]any){
		"a nonce":         func(c map[string]any) { c["nonce"] = "n" },
		"no logout event": func(c map[string]any) { delete(c, "events") },
		"a stale iat":     func(c map[string]any) { c["iat"] = float64(time.Now().Add(-time.Hour).Unix()) },
		"neither sub/sid": func(c map[string]any) { delete(c, "sub"); delete(c, "sid") },
		"no jti":          func(c map[string]any) { delete(c, "jti") },
	} {
		t.Run("a token with "+name+" ends nothing", func(t *testing.T) {
			claims := upstreamLogoutClaims()
			mutate(claims)
			stubUpstreamJWT(t, claims)
			svc, sessions, finder := newSvc(t)
			require.Error(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
			assert.Empty(t, finder.calls)
			assert.Empty(t, sessions.revokedSessions)
		})
	}
}
