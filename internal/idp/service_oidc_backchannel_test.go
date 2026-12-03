package idp

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	jwtlib "github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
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

// TOK-015: an upstream OpenID provider's logout token, verified with that
// provider's keys, ends the sessions brokered from its session.
func TestFederationService_HandleOIDCBackchannelLogout(t *testing.T) {
	newSvc := func(t *testing.T, expectLookup bool) (*federationService, *mockSessionService, sqlmock.Sqlmock) {
		gdb, mock := newMockGormDB(t)
		sessions := &mockSessionService{}
		if expectLookup {
			mock.ExpectQuery(`SELECT user_id, user_session_uuid FROM "user_sessions" WHERE .*idp_session_id = \$\d+`).
				WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_session_uuid"}).AddRow(int64(30), uuid.MustParse("11111111-1111-1111-1111-111111111111")))
		}
		return &federationService{
			db:             gdb,
			samlStore:      newFakeSAMLStore(),
			sessionService: sessions,
			idpRepo: &mockIdentityProviderRepo{findByIdentifierFn: func(string) (*IdentityProvider, error) {
				return activeOIDCProvider("idp-1"), nil
			}},
		}, sessions, mock
	}

	t.Run("sid ends the sessions brokered from that upstream session", func(t *testing.T) {
		stubUpstreamJWT(t, upstreamLogoutClaims())
		svc, sessions, mock := newSvc(t, true)
		require.NoError(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
		assert.Equal(t, []uuid.UUID{uuid.MustParse("11111111-1111-1111-1111-111111111111")}, sessions.revokedSessions)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a replayed token is refused", func(t *testing.T) {
		claims := upstreamLogoutClaims()
		stubUpstreamJWT(t, claims)
		svc, _, _ := newSvc(t, true)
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
			svc, sessions, _ := newSvc(t, false)
			require.Error(t, svc.HandleOIDCBackchannelLogout(context.Background(), "idp-1", "token"))
			assert.Empty(t, sessions.revokedSessions)
		})
	}
}
