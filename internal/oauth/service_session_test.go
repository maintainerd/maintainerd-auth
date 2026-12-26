package oauth

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newOAuthSessionSvc(
	db *gorm.DB,
	userRepo *mockUserRepo,
	refreshTokenRepo *mockOAuthRefreshTokenRepo,
	authEventSvc *mockAuthEventService,
) OAuthSessionService {
	return &oauthSessionService{
		db:               db,
		clientRepo:       &mockClientRepo{},
		userRepo:         userRepo,
		refreshTokenRepo: refreshTokenRepo,
		authEventService: authEventSvc,
		sessions:         &recordingSessionEnder{},
		replay:           newLogoutTokenReplay(nil),
	}
}

// recordingSessionEnder records the session rows logout asks authn to end.
type recordingSessionEnder struct {
	calls  int
	userID int64
	only   *uuid.UUID
	reason string
	err    error
}

func (r *recordingSessionEnder) EndSessions(_ context.Context, userID int64, only *uuid.UUID, reason string) error {
	r.calls++
	r.userID, r.only, r.reason = userID, only, reason
	return r.err
}

func expectSessionClientURILookup(mock sqlmock.Sqlmock, uri, clientID string) {
	rows := sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
		"client_type", "domain", "identifier", "secret", "status",
		"is_default", "is_system", "token_endpoint_auth_method",
		"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
		"require_consent", "created_at", "updated_at",
	}).AddRow(
		10, uuid.New(), 1, int64(100), "test-client", "Test Client",
		"spa", nil, clientID, nil, "active",
		false, false, "none",
		`{}`, `{}`, nil, nil,
		false, time.Now(), time.Now(),
	)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(
		sqlmock.NewRows([]string{"client_uri_id", "client_uri_uuid", "tenant_id", "client_id", "uri", "type", "created_at", "updated_at"}).
			AddRow(1, uuid.New(), 1, 10, uri, shared.ClientURITypeLogout, time.Now(), time.Now()),
	)
}

// ── TestOAuthSessionService_EndSession ──────────────────────────────────────

func TestOAuthSessionService_EndSession(t *testing.T) {
	ctx := context.Background()

	t.Run("no id_token_hint returns empty redirect", func(t *testing.T) {
		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{})
		require.Nil(t, oerr)
		assert.Empty(t, redirect)
	})

	t.Run("id_token_hint valid finds user revokes sessions", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectSessionClientURILookup(mock, "https://example.com/logout", "my-client")

		token, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub-123", "https://auth.example.com", "my-client", "default-provider", &jwt.UserProfile{}, "", nil)
		require.NoError(t, err)

		svc := newOAuthSessionSvc(db,
			&mockUserRepo{
				findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
					return &User{UserID: 42, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{
			IDTokenHint:           token,
			ClientID:              "my-client",
			PostLogoutRedirectURI: "https://example.com/logout",
			State:                 "state123",
		})
		require.Nil(t, oerr)
		assert.Equal(t, "https://example.com/logout?state=state123", redirect)
		// EndSession ends the browser session, not only its refresh tokens:
		// revoking refresh tokens alone left the browser signed in. The hint
		// carries no sid, so every live session of the user ends.
		ended := svc.(*oauthSessionService).sessions.(*recordingSessionEnder)
		assert.Equal(t, 1, ended.calls)
		assert.Equal(t, int64(42), ended.userID)
		assert.Nil(t, ended.only)
		assert.Equal(t, shared.SessionRevokeLogout, ended.reason)
	})

	t.Run("post_logout_redirect with no state", func(t *testing.T) {
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectSessionClientURILookup(mock, "https://example.com/logout", "my-client")

		token, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub-123", "https://auth.example.com", "my-client", "default-provider", &jwt.UserProfile{}, "", nil)
		require.NoError(t, err)

		svc := newOAuthSessionSvc(db,
			&mockUserRepo{
				findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
					return &User{UserID: 42, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{
			IDTokenHint:           token,
			ClientID:              "my-client",
			PostLogoutRedirectURI: "https://example.com/logout",
		})
		require.Nil(t, oerr)
		assert.Equal(t, "https://example.com/logout", redirect)
	})

	t.Run("post_logout_redirect invalid URL", func(t *testing.T) {
		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{
			PostLogoutRedirectURI: "://invalid-url",
		})
		require.Nil(t, oerr)
		assert.Empty(t, redirect)
	})

	// OAU-007: a client_id that is not the hint's audience is refused, not
	// silently ignored (RP-Initiated Logout 1.0 §2).
	t.Run("id_token_hint for another client is refused", func(t *testing.T) {
		initTestJWTKeysService(t)

		token, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub-456", "https://auth.example.com", "other-client", "default-provider", &jwt.UserProfile{}, "", nil)
		require.NoError(t, err)

		svc := newOAuthSessionSvc(nil,
			&mockUserRepo{
				findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
					return nil, nil
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{
			IDTokenHint: token,
			ClientID:    "my-client",
		})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Empty(t, redirect)
	})
}

// ── TestOAuthSessionService_BackchannelLogout ───────────────────────────────

func TestOAuthSessionService_BackchannelLogout(t *testing.T) {
	ctx := context.Background()

	t.Run("invalid token", func(t *testing.T) {
		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: "garbage-token"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "logout_token is invalid or expired")
	})

	t.Run("expired token", func(t *testing.T) {
		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: "expired-token"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "logout_token is invalid or expired")
	})

	t.Run("missing sub claim", func(t *testing.T) {
		orig := oauthSessionValidateTokenWithContext
		defer func() { oauthSessionValidateTokenWithContext = orig }()
		oauthSessionValidateTokenWithContext = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{"client_id": "my-client"}, nil
		}

		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: "valid-no-sub"})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Contains(t, oerr.Description, "sub")
	})

	t.Run("valid logout_token revokes sessions", func(t *testing.T) {
		initTestJWTKeysService(t)

		token, err := jwt.GenerateLogoutToken("https://auth.example.com", "my-client", "user-sub-789", "")
		require.NoError(t, err)

		svc := newOAuthSessionSvc(nil,
			&mockUserRepo{
				findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
					return &User{UserID: 99, UserUUID: uuid.New(), Email: "a@b.com"}, nil
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: token})
		require.Nil(t, oerr)
	})

	t.Run("valid logout_token user not found no revoke", func(t *testing.T) {
		initTestJWTKeysService(t)

		token, err := jwt.GenerateLogoutToken("https://auth.example.com", "my-client", "user-sub-none", "")
		require.NoError(t, err)

		svc := newOAuthSessionSvc(nil,
			&mockUserRepo{
				findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
					return nil, nil
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: token})
		require.Nil(t, oerr)
	})

	t.Run("valid logout_token user lookup error", func(t *testing.T) {
		initTestJWTKeysService(t)

		token, err := jwt.GenerateLogoutToken("https://auth.example.com", "my-client", "user-sub-err", "")
		require.NoError(t, err)

		svc := newOAuthSessionSvc(nil,
			&mockUserRepo{
				findBySubAndClientIDFn: func(sub, clientID string) (*User, error) {
					return nil, errors.New("db error")
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: token})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// These cases could not exist before: the endpoint is unauthenticated and
// accepted ANY signed token carrying a sub, so an ID token — which every relying
// party is handed by design — revoked all of a user's refresh tokens.
func TestOAuthSessionService_BackchannelLogout_TokenShape(t *testing.T) {
	ctx := context.Background()

	newSvc := func() OAuthSessionService {
		return newOAuthSessionSvc(nil,
			&mockUserRepo{
				findBySubAndClientIDFn: func(string, string) (*User, error) {
					return &User{UserID: 99, UserUUID: uuid.New()}, nil
				},
			},
			&mockOAuthRefreshTokenRepo{},
			&mockAuthEventService{})
	}

	t.Run("an access token is refused: no events claim", func(t *testing.T) {
		initTestJWTKeysService(t)
		token, err := jwt.GenerateAccessToken("user-sub", "openid", "https://auth.example.com", "my-client", "my-client", "default-provider")
		require.NoError(t, err)

		oerr := newSvc().BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: token})
		require.NotNil(t, oerr)
		assert.Contains(t, oerr.Description, "events claim")
	})

	t.Run("a nonce is forbidden", func(t *testing.T) {
		orig := oauthSessionValidateTokenWithContext
		defer func() { oauthSessionValidateTokenWithContext = orig }()
		oauthSessionValidateTokenWithContext = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{
				"sub":    "user-sub",
				"jti":    "jti-nonce-case",
				"nonce":  "n-0S6_WzA2Mj",
				"events": map[string]any{jwt.BackchannelLogoutEventURI: map[string]any{}},
			}, nil
		}

		oerr := newSvc().BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: "x"})
		require.NotNil(t, oerr)
		assert.Contains(t, oerr.Description, "nonce")
	})

	t.Run("a jti may only be used once", func(t *testing.T) {
		orig := oauthSessionValidateTokenWithContext
		defer func() { oauthSessionValidateTokenWithContext = orig }()
		oauthSessionValidateTokenWithContext = func(context.Context, string) (jwtlib.MapClaims, error) {
			return jwtlib.MapClaims{
				"sub":    "user-sub",
				"jti":    "jti-replay-case",
				"events": map[string]any{jwt.BackchannelLogoutEventURI: map[string]any{}},
			}, nil
		}

		svc := newSvc()
		require.Nil(t, svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: "x"}))

		oerr := svc.BackchannelLogout(ctx, OAuthBackchannelLogoutRequestDTO{LogoutToken: "x"})
		require.NotNil(t, oerr)
		assert.Contains(t, oerr.Description, "already been used")
	})
}

// ── TestOAuthSessionService_validateClientPostLogoutRedirect ────────────────

func TestOAuthSessionService_validateClientPostLogoutRedirect(t *testing.T) {
	t.Run("empty clientID returns false", func(t *testing.T) {
		svc := &oauthSessionService{db: nil}
		assert.False(t, svc.validateClientPostLogoutRedirect("", "https://x.com"))
	})

	t.Run("client not found returns false", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnError(gorm.ErrRecordNotFound)

		svc := &oauthSessionService{db: db}
		assert.False(t, svc.validateClientPostLogoutRedirect("unknown", "https://x.com"))
	})

	t.Run("no matching URI returns false", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "test-client", "Test Client",
			"spa", nil, "my-client", nil, "active",
			false, false, "none",
			`{}`, `{}`, nil, nil,
			false, time.Now(), time.Now(),
		)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(
			sqlmock.NewRows([]string{"client_uri_id", "client_uri_uuid", "tenant_id", "client_id", "uri", "type", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), 1, 10, "https://other.com/cb", "redirect", time.Now(), time.Now()),
		)

		svc := &oauthSessionService{db: db}
		assert.False(t, svc.validateClientPostLogoutRedirect("my-client", "https://x.com"))
	})

	t.Run("matching URI returns true", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "test-client", "Test Client",
			"spa", nil, "my-client", nil, "active",
			false, false, "none",
			`{}`, `{}`, nil, nil,
			false, time.Now(), time.Now(),
		)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(
			sqlmock.NewRows([]string{"client_uri_id", "client_uri_uuid", "tenant_id", "client_id", "uri", "type", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), 1, 10, "https://example.com/logout", shared.ClientURITypeLogout, time.Now(), time.Now()),
		)

		svc := &oauthSessionService{db: db}
		assert.True(t, svc.validateClientPostLogoutRedirect("my-client", "https://example.com/logout"))
	})

	// INVERTED. The match used to ignore ClientURI.Type entirely, so a
	// cors_origin_uri registered only so a browser could call the API was a valid
	// place to land a user after logout.
	t.Run("a non-logout URI type does not match", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "test-client", "Test Client",
			"spa", nil, "my-client", nil, "active",
			false, false, "none",
			`{}`, `{}`, nil, nil,
			false, time.Now(), time.Now(),
		)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(
			sqlmock.NewRows([]string{"client_uri_id", "client_uri_uuid", "tenant_id", "client_id", "uri", "type", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), 1, 10, "https://example.com/logout", shared.ClientURITypeCORSOrigin, time.Now(), time.Now()),
		)

		svc := &oauthSessionService{db: db}
		assert.False(t, svc.validateClientPostLogoutRedirect("my-client", "https://example.com/logout"))
	})

	t.Run("nil ClientURIs returns false", func(t *testing.T) {
		db, mock := newMockDB(t)
		rows := sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "identity_provider_id", "name", "display_name",
			"client_type", "domain", "identifier", "secret", "status",
			"is_default", "is_system", "token_endpoint_auth_method",
			"grant_types", "response_types", "access_token_ttl", "refresh_token_ttl",
			"require_consent", "created_at", "updated_at",
		}).AddRow(
			10, uuid.New(), 1, int64(100), "test-client", "Test Client",
			"spa", nil, "my-client", nil, "active",
			false, false, "none",
			`{}`, `{}`, nil, nil,
			false, time.Now(), time.Now(),
		)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(rows)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)).WillReturnRows(sqlmock.NewRows(nil))

		svc := &oauthSessionService{db: db}
		assert.False(t, svc.validateClientPostLogoutRedirect("my-client", "https://x.com"))
	})
}

// ── TestOAuthSessionService_EndSession_Additional ───────────────────────────

func TestOAuthSessionService_EndSession_Additional(t *testing.T) {
	ctx := context.Background()

	// RP-Initiated Logout 1.0 §2; OpenID conformance oidcc-rp-initiated-logout-
	// bad-id-token-hint / -modified-id-token-hint: an invalid hint is refused, so
	// the handler neither ends the session nor clears the browser's cookies.
	t.Run("invalid id_token_hint is refused", func(t *testing.T) {
		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{
			IDTokenHint:           "garbage",
			PostLogoutRedirectURI: "https://app.example.com/logged-out",
		})
		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_request", oerr.Code)
		assert.Empty(t, redirect)
	})

	t.Run("dangerous post_logout_redirect_uri ignored", func(t *testing.T) {
		svc := newOAuthSessionSvc(nil, &mockUserRepo{}, &mockOAuthRefreshTokenRepo{}, &mockAuthEventService{})

		redirect, oerr := svc.EndSession(ctx, OAuthEndSessionRequestDTO{
			PostLogoutRedirectURI: "javascript:alert(1)",
			ClientID:              "my-client",
		})
		require.Nil(t, oerr)
		assert.Empty(t, redirect)
	})
}

func TestOAuthSessionService_TerminateSessions(t *testing.T) {
	sid := uuid.New()

	t.Run("a sid ends only that session", func(t *testing.T) {
		ended := &recordingSessionEnder{}
		svc := &oauthSessionService{sessions: ended, refreshTokenRepo: &mockOAuthRefreshTokenRepo{}}
		require.NoError(t, svc.terminateSessions(context.Background(), 7, sid.String()))
		require.Equal(t, 1, ended.calls)
		require.NotNil(t, ended.only)
		assert.Equal(t, sid, *ended.only)
		assert.Equal(t, int64(7), ended.userID)
	})
	t.Run("no usable sid ends every session", func(t *testing.T) {
		ended := &recordingSessionEnder{}
		svc := &oauthSessionService{sessions: ended, refreshTokenRepo: &mockOAuthRefreshTokenRepo{}}
		require.NoError(t, svc.terminateSessions(context.Background(), 7, "not-a-uuid"))
		require.Equal(t, 1, ended.calls)
		assert.Nil(t, ended.only)
	})
	t.Run("a failure is returned: the browser is still signed in", func(t *testing.T) {
		ended := &recordingSessionEnder{err: errors.New("db down")}
		svc := &oauthSessionService{sessions: ended, refreshTokenRepo: &mockOAuthRefreshTokenRepo{}}
		require.Error(t, svc.terminateSessions(context.Background(), 7, ""))
		assert.Equal(t, 1, ended.calls)
	})
	t.Run("no session store ends nothing", func(t *testing.T) {
		svc := &oauthSessionService{refreshTokenRepo: &mockOAuthRefreshTokenRepo{}}
		require.NoError(t, svc.terminateSessions(context.Background(), 7, sid.String()))
	})
}
