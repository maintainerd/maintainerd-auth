package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// OAU-011 / ARC-022: a refreshed access token must stay addressed to the API the
// family was authorized for. SPA libraries do not resend `audience` on refresh;
// before the fix the refreshed token fell back to aud = client_id and the API
// rejected every call after the first refresh.
func TestExchangeRefreshToken_Audience(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	const api = "https://api.example.com"

	// The client fixture is client_id 10 / identifier "my-client", tenant 1.
	stored := func(aud *string) *OAuthRefreshToken {
		return &OAuthRefreshToken{
			OAuthRefreshTokenID: 1,
			FamilyID:            uuid.New(),
			ClientID:            10,
			UserID:              1,
			TenantID:            1,
			Scope:               parseScopeFields("openid offline_access"),
			ExpiresAt:           time.Now().Add(time.Hour),
			Audience:            aud,
		}
	}

	// captureAud swaps the mint seam for one that records the `aud` argument.
	captureAud := func(t *testing.T) *string {
		t.Helper()
		var got string
		orig := oauthTokenGenerateAccessTokenWithOptionsContext
		t.Cleanup(func() { oauthTokenGenerateAccessTokenWithOptionsContext = orig })
		oauthTokenGenerateAccessTokenWithOptionsContext = func(ctx context.Context, sub, scope, iss, aud, clientID, providerID string, opts *jwt.AccessTokenOptions) (string, error) {
			got = aud
			return orig(ctx, sub, scope, iss, aud, clientID, providerID, opts)
		}
		return &got
	}

	newSvc := func(t *testing.T, rt *OAuthRefreshToken, created **OAuthRefreshToken) (OAuthTokenService, sqlmock.Sqlmock) {
		t.Helper()
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthRefreshTokenRepo{
				findByTokenHashFn: func(string) (*OAuthRefreshToken, error) { return rt, nil },
				revokeByIDFn:      func(int64) error { return nil },
				createFn: func(n *OAuthRefreshToken) (*OAuthRefreshToken, error) {
					*created = n
					return n, nil
				},
			},
			&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1, UserUUID: uuid.New(), Email: "u@example.com"}, nil
			}},
			&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
				return &UserIdentity{Sub: "sub-1"}, nil
			}},
			&mockAuthEventService{})
		return svc, mock
	}

	t.Run("no audience on the request reuses the family's API audience", func(t *testing.T) {
		got := captureAud(t)
		var created *OAuthRefreshToken
		svc, mock := newSvc(t, stored(ptr.Ptr(api)), &created)
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"name"}))
		mock.ExpectCommit()

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.Nil(t, oerr)
		assert.Equal(t, api, *got, "the refreshed access token must keep the API audience")
		require.NotNil(t, created, "rotation must write a new refresh token")
		require.NotNil(t, created.Audience, "the rotated token must carry the audience to the next refresh")
		assert.Equal(t, api, *created.Audience)
	})

	t.Run("a family with no API audience keeps aud = client_id", func(t *testing.T) {
		got := captureAud(t)
		var created *OAuthRefreshToken
		svc, mock := newSvc(t, stored(nil), &created)
		mock.ExpectBegin()
		mock.ExpectCommit()

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.Nil(t, oerr)
		assert.Equal(t, "my-client", *got)
		require.NotNil(t, created)
		assert.Nil(t, created.Audience)
	})

	t.Run("a refresh may not swap in a different audience", func(t *testing.T) {
		var created *OAuthRefreshToken
		svc, mock := newSvc(t, stored(ptr.Ptr(api)), &created)
		mock.ExpectBegin()
		mock.ExpectRollback()

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw", Audience: "https://other.example.com",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
		assert.Nil(t, created)
	})

	t.Run("a revoked client-to-API grant stops the refresh", func(t *testing.T) {
		var created *OAuthRefreshToken
		svc, mock := newSvc(t, stored(ptr.Ptr(api)), &created)
		mock.ExpectBegin()
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT count(*)`)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectRollback()

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_target", oerr.Code)
	})
}

type fakeSessionValidator struct {
	err     error
	touched []uuid.UUID
}

func (f *fakeSessionValidator) ValidateAndTouch(_ context.Context, id uuid.UUID, _ int64) error {
	f.touched = append(f.touched, id)
	return f.err
}

// TOK-020: the refresh grant must check the family's browser session and touch
// it. Before the fix an external app that only called its own API let the
// session idle out while refresh kept minting tokens with the dead `sid`.
func TestExchangeRefreshToken_Session(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	sid := uuid.New()

	newSvc := func(t *testing.T, sess *uuid.UUID, v *fakeSessionValidator) (OAuthTokenService, sqlmock.Sqlmock) {
		t.Helper()
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{},
			&mockOAuthRefreshTokenRepo{
				findByTokenHashFn: func(string) (*OAuthRefreshToken, error) {
					return &OAuthRefreshToken{
						OAuthRefreshTokenID: 1, FamilyID: uuid.New(), ClientID: 10, UserID: 1, TenantID: 1,
						Scope: parseScopeFields("openid offline_access"), ExpiresAt: time.Now().Add(time.Hour),
						UserSessionUUID: sess,
					}, nil
				},
				revokeByIDFn: func(int64) error { return nil },
			},
			&mockUserRepo{findByIDFn: func(_ any, _ ...string) (*User, error) {
				return &User{UserID: 1, UserUUID: uuid.New(), Email: "u@example.com"}, nil
			}},
			&mockUserIdentityRepo{findByUserIDAndClientIDFn: func(_, _ int64) (*UserIdentity, error) {
				return &UserIdentity{Sub: "sub-1"}, nil
			}},
			&mockAuthEventService{})
		svc.SetSessionValidator(v)
		return svc, mock
	}

	t.Run("an ended session is invalid_grant and mints nothing", func(t *testing.T) {
		v := &fakeSessionValidator{err: errors.New("session has expired due to inactivity")}
		svc, _ := newSvc(t, &sid, v)

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.NotNil(t, oerr)
		assert.Equal(t, "invalid_grant", oerr.Code)
	})

	t.Run("a live session is touched and the refresh succeeds", func(t *testing.T) {
		v := &fakeSessionValidator{}
		svc, mock := newSvc(t, &sid, v)
		mock.ExpectBegin()
		mock.ExpectCommit()

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.Nil(t, oerr)
		assert.Equal(t, []uuid.UUID{sid}, v.touched, "refresh must count as activity on the session")
	})

	t.Run("a token issued outside a browser session is not session-checked", func(t *testing.T) {
		v := &fakeSessionValidator{err: errors.New("must not be called")}
		svc, mock := newSvc(t, nil, v)
		mock.ExpectBegin()
		mock.ExpectCommit()

		_, oerr := svc.Exchange(ctx, OAuthTokenRequestDTO{
			GrantType: "refresh_token", RefreshToken: "raw",
		}, OAuthClientCredentials{ClientID: "my-client"})

		require.Nil(t, oerr)
		assert.Empty(t, v.touched)
	})
}

// accessTokenAudience decodes the (already signed) token's payload and returns
// its single `aud`. Signature checks are out of scope here; the claim is.
func accessTokenAudience(t *testing.T, tok string) string {
	t.Helper()
	parts := strings.Split(tok, ".")
	require.Len(t, parts, 3)
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Aud any `json:"aud"`
	}
	require.NoError(t, json.Unmarshal(raw, &claims))
	switch v := claims.Aud.(type) {
	case string:
		return v
	case []any:
		require.Len(t, v, 1)
		s, _ := v[0].(string)
		return s
	}
	t.Fatalf("unexpected aud %#v", claims.Aud)
	return ""
}
