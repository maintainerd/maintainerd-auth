package authn

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefreshToken(t *testing.T) {
	initTestJWTKeysService(t)

	const sub = "user-sub-1"
	const clientID = "test-client"
	const providerID = "test-provider"

	newRefreshToken := func(t *testing.T) string {
		t.Helper()
		tok, err := jwt.GenerateRefreshTokenWithContext(context.Background(), sub, "https://auth.example.com", clientID, providerID)
		require.NoError(t, err)
		return tok
	}

	userFound := func(t *testing.T) *mockUserRepo {
		return &mockUserRepo{findBySubAndClientIDFn: func(_, _ string) (*User, error) { return buildActiveUser(t, "pw"), nil }}
	}
	clientFound := &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return buildActiveClient(), nil }}

	t.Run("empty token is rejected", func(t *testing.T) {
		svc := &loginService{}
		_, err := svc.RefreshToken(context.Background(), "   ", "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "refresh token is required")
	})

	t.Run("malformed token is rejected", func(t *testing.T) {
		svc := &loginService{}
		_, err := svc.RefreshToken(context.Background(), "not-a-jwt", "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid or expired refresh token")
	})

	t.Run("access token is rejected at refresh endpoint", func(t *testing.T) {
		access, _, _, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, sub, buildActiveUser(t, "pw"), buildActiveClient(), tokenAuthContext{ACR: jwt.ACRLevel1})
		require.NoError(t, err)
		svc := &loginService{}
		_, err = svc.RefreshToken(context.Background(), access, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a refresh token")
	})

	t.Run("user not found", func(t *testing.T) {
		svc := &loginService{
			userRepo:       &mockUserRepo{findBySubAndClientIDFn: func(_, _ string) (*User, error) { return nil, nil }},
			clientRepo:     clientFound,
			sessionService: &mockSessionService{},
		}
		_, err := svc.RefreshToken(context.Background(), newRefreshToken(t), "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("client not found", func(t *testing.T) {
		svc := &loginService{
			userRepo:       userFound(t),
			clientRepo:     &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) { return nil, nil }},
			sessionService: &mockSessionService{},
		}
		_, err := svc.RefreshToken(context.Background(), newRefreshToken(t), "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "client not found")
	})

	// AUN-020: disabling a client must stop its sessions from rotating refresh
	// credentials, like every interactive entry point already refuses it.
	t.Run("inactive client is rejected", func(t *testing.T) {
		boundSession := uuid.New()
		token, err := jwt.GenerateRefreshTokenWithOptionsContext(context.Background(), sub,
			"https://auth.example.com", clientID, providerID,
			&jwt.RefreshTokenOptions{SessionID: boundSession.String()})
		require.NoError(t, err)
		svc := &loginService{
			userRepo: userFound(t),
			clientRepo: &mockClientRepo{findByClientIDAndIdentityProviderFn: func(_, _ string) (*Client, error) {
				c := buildActiveClient()
				c.Status = shared.StatusInactive
				return c, nil
			}},
			sessionService: &mockSessionService{},
			jtiDenylist:    &recordingLogoutJTIDenylister{},
		}
		resp, err := svc.RefreshToken(context.Background(), token, "")
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, err, &unauthorized)
		assert.Nil(t, resp)
	})

	// A refresh must NEVER establish a session. It used to, which meant a stolen
	// refresh token defeated every session-revoking control: after "sign out
	// everywhere" or a password reset the thief omitted the access-token cookie
	// and was handed a brand-new session.
	t.Run("refresh with no bound session is rejected, not granted a new one", func(t *testing.T) {
		created := false
		svc := &loginService{
			userRepo:   userFound(t),
			clientRepo: clientFound,
			sessionService: &mockSessionService{
				createSessionFn: func(_ context.Context, _ int64, _, _ string) (*UserSession, error) {
					created = true
					return &UserSession{UserSessionUUID: uuid.New()}, nil
				},
			},
			jtiDenylist: &recordingLogoutJTIDenylister{},
		}
		_, err := svc.RefreshToken(context.Background(), newRefreshToken(t), "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not bound to a session")
		assert.False(t, created, "a refresh must never mint a session")
	})

	t.Run("happy path reuses the bound session and rotates the refresh token", func(t *testing.T) {
		denylist := &recordingLogoutJTIDenylister{}
		boundSession := uuid.New()
		token, err := jwt.GenerateRefreshTokenWithOptionsContext(context.Background(), sub,
			"https://auth.example.com", clientID, providerID,
			&jwt.RefreshTokenOptions{SessionID: boundSession.String()})
		require.NoError(t, err)

		svc := &loginService{
			minter:         jwt.Minter{},
			userRepo:       userFound(t),
			clientRepo:     clientFound,
			sessionService: &mockSessionService{},
			jtiDenylist:    denylist,
		}
		resp, err := svc.RefreshToken(context.Background(), token, "")
		require.NoError(t, err)
		assert.NotEmpty(t, resp.AccessToken)
		assert.NotEmpty(t, resp.IDToken)
		assert.NotEmpty(t, resp.RefreshToken)
		require.NotNil(t, resp.SessionID)
		assert.Equal(t, boundSession.String(), *resp.SessionID, "the session must carry through rotation")
		// The consumed refresh token must be denylisted (single-use rotation).
		assert.NotEmpty(t, denylist.jti, "consumed refresh token should be denylisted")
	})

	// The signed claim wins over anything the caller supplies, so a caller cannot
	// pick which session to attach a refresh to.
	t.Run("signed sid takes precedence over the caller-supplied session id", func(t *testing.T) {
		signed := uuid.New()
		token, err := jwt.GenerateRefreshTokenWithOptionsContext(context.Background(), sub,
			"https://auth.example.com", clientID, providerID,
			&jwt.RefreshTokenOptions{SessionID: signed.String()})
		require.NoError(t, err)

		var validated uuid.UUID
		svc := &loginService{
			minter:     jwt.Minter{},
			userRepo:   userFound(t),
			clientRepo: clientFound,
			sessionService: &mockSessionService{
				validateAndTouchFn: func(_ context.Context, id uuid.UUID, _ int64) error {
					validated = id
					return nil
				},
			},
			jtiDenylist: &recordingLogoutJTIDenylister{},
		}
		_, err = svc.RefreshToken(context.Background(), token, uuid.New().String())
		require.NoError(t, err)
		assert.Equal(t, signed, validated)
	})

	t.Run("reuses a valid supplied session", func(t *testing.T) {
		existing := uuid.New().String()
		var touched bool
		svc := &loginService{
			minter:     jwt.Minter{},
			userRepo:   userFound(t),
			clientRepo: clientFound,
			sessionService: &mockSessionService{
				validateAndTouchFn: func(_ context.Context, sid uuid.UUID, _ int64) error {
					touched = true
					assert.Equal(t, existing, sid.String())
					return nil
				},
				createSessionFn: func(_ context.Context, _ int64, _, _ string) (*UserSession, error) {
					t.Fatal("must not create a new session when reusing a valid one")
					return nil, nil
				},
			},
		}
		resp, err := svc.RefreshToken(context.Background(), newRefreshToken(t), existing)
		require.NoError(t, err)
		assert.True(t, touched)
		require.NotNil(t, resp.SessionID)
		assert.Equal(t, existing, *resp.SessionID)
	})

	// PLT-054, through the handler: an outage while the session or the token's
	// revocation is read is a 5xx that leaves the cookies, so the user is still
	// signed in when it ends. An ended session clears them.
	t.Run("an outage does not sign the user out", func(t *testing.T) {
		sessionErr := error(nil)
		h := NewLoginHandler(&loginService{
			userRepo:   userFound(t),
			clientRepo: clientFound,
			sessionService: &mockSessionService{
				validateAndTouchFn: func(context.Context, uuid.UUID, int64) error { return sessionErr },
			},
		})
		refresh := func() *httptest.ResponseRecorder {
			r := withSecurityCtx(newLoginRequest(t, http.MethodPost, "/refresh-token", nil))
			r.AddCookie(&http.Cookie{Name: "__Secure-refresh_token", Value: newRefreshToken(t)}) // #nosec G124 -- a request cookie in a test
			r.Header.Set("X-Session-ID", uuid.NewString())
			w := httptest.NewRecorder()
			h.RefreshToken(w, r)
			return w
		}

		sessionErr = errors.New("connection refused")
		w := refresh()
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Empty(t, w.Result().Cookies(), "the cookies are left alone")

		sessionErr = apperror.NewUnauthorized("session has expired")
		w = refresh()
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.NotEmpty(t, w.Result().Cookies(), "a dead session's cookies are cleared")

		jwt.SetJTIChecker(func(context.Context, string) (bool, error) { return false, errors.New("connection refused") })
		t.Cleanup(jwt.ResetJTIChecker)
		w = refresh()
		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Empty(t, w.Result().Cookies())
	})

	t.Run("invalid supplied session forces re-login", func(t *testing.T) {
		svc := &loginService{
			userRepo:   userFound(t),
			clientRepo: clientFound,
			sessionService: &mockSessionService{
				validateAndTouchFn: func(_ context.Context, _ uuid.UUID, _ int64) error {
					return apperror.NewUnauthorized("session has expired")
				},
			},
		}
		_, err := svc.RefreshToken(context.Background(), newRefreshToken(t), uuid.New().String())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "session is no longer valid")
	})

	// AUN-021: a refresh is not an authentication. The original auth time must
	// survive rotation on all three tokens, or one MFA at login keeps passing
	// every "fresh step-up" gate for the life of the session.
	t.Run("refresh keeps the original auth time and acr", func(t *testing.T) {
		authTime := time.Now().Add(-time.Hour).Truncate(time.Second)
		token, err := jwt.GenerateRefreshTokenWithOptionsContext(context.Background(), sub,
			"https://auth.example.com", clientID, providerID,
			&jwt.RefreshTokenOptions{SessionID: uuid.New().String(), ACR: jwt.ACRLevel2, AuthTime: authTime})
		require.NoError(t, err)
		svc := &loginService{
			minter:         jwt.Minter{},
			userRepo:       userFound(t),
			clientRepo:     clientFound,
			sessionService: &mockSessionService{},
			jtiDenylist:    &recordingLogoutJTIDenylister{},
		}

		resp, err := svc.RefreshToken(context.Background(), token, "")
		require.NoError(t, err)

		for name, tok := range map[string]string{"access": resp.AccessToken, "id": resp.IDToken, "refresh": resp.RefreshToken} {
			claims, err := jwt.ValidateTokenWithContext(context.Background(), tok)
			require.NoError(t, err, name)
			assert.Equal(t, float64(authTime.Unix()), claims["auth_time"], name)
		}
		access, err := jwt.ValidateTokenWithContext(context.Background(), resp.AccessToken)
		require.NoError(t, err)
		assert.Equal(t, jwt.ACRLevel2, access["acr"], "the session's assurance level still survives refresh")
	})

	t.Run("refresh of a token without auth_time does not invent a fresh one", func(t *testing.T) {
		token, err := jwt.GenerateRefreshTokenWithOptionsContext(context.Background(), sub,
			"https://auth.example.com", clientID, providerID,
			&jwt.RefreshTokenOptions{SessionID: uuid.New().String(), ACR: jwt.ACRLevel2})
		require.NoError(t, err)
		svc := &loginService{
			minter:         jwt.Minter{},
			userRepo:       userFound(t),
			clientRepo:     clientFound,
			sessionService: &mockSessionService{},
			jtiDenylist:    &recordingLogoutJTIDenylister{},
		}

		resp, err := svc.RefreshToken(context.Background(), token, "")
		require.NoError(t, err)
		access, err := jwt.ValidateTokenWithContext(context.Background(), resp.AccessToken)
		require.NoError(t, err)
		assert.NotContains(t, access, "auth_time", "step-up gates must re-challenge, not see a fresh factor")
	})

	t.Run("malformed supplied session id is rejected", func(t *testing.T) {
		svc := &loginService{
			userRepo:       userFound(t),
			clientRepo:     clientFound,
			sessionService: &mockSessionService{},
		}
		_, err := svc.RefreshToken(context.Background(), newRefreshToken(t), "not-a-uuid")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid session id")
	})
}

func TestSessionIDFromAccessToken(t *testing.T) {
	initTestJWTKeysService(t)

	t.Run("extracts sid from a token set", func(t *testing.T) {
		sid := uuid.New().String()
		access, _, _, err := generateTokenSetWithAuthContext(context.Background(), jwt.Minter{}, "user-sub-1", buildActiveUser(t, "pw"), buildActiveClient(), tokenAuthContext{ACR: jwt.ACRLevel1, SessionID: sid})
		require.NoError(t, err)
		assert.Equal(t, sid, sessionIDFromAccessToken(access))
	})

	t.Run("empty input returns empty", func(t *testing.T) {
		assert.Equal(t, "", sessionIDFromAccessToken("  "))
	})

	t.Run("garbage input returns empty", func(t *testing.T) {
		assert.Equal(t, "", sessionIDFromAccessToken("not-a-jwt"))
	})
}
