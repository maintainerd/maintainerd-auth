package oauth

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// activeUserRepo knows one active user, under every sub.
func activeUserRepo() *mockUserRepo {
	return &mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) {
		return &User{UserID: 42, UserUUID: uuid.New(), Status: shared.StatusActive}, nil
	}}
}

// OAU-052: who a token speaks for, and whether they may still use it.
func TestLiveTokenSubject(t *testing.T) {
	down := errors.New("connection refused")
	sid, userUUID := uuid.New(), uuid.New()
	find := func(status string, err error) func(string, string) (*User, error) {
		return func(sub, clientID string) (*User, error) {
			assert.Equal(t, "app", clientID)
			if err != nil || sub != "sub-1" {
				return nil, err
			}
			return &User{UserID: 9, Status: status}, nil
		}
	}
	byUUID := func(status string) func(uuid.UUID, int64) (*User, error) {
		return func(id uuid.UUID, tenantID int64) (*User, error) {
			assert.Equal(t, int64(3), tenantID)
			if id != userUUID {
				return nil, nil
			}
			return &User{UserID: 9, UserUUID: id, Status: status}, nil
		}
	}
	active, suspended := shared.StatusActive, shared.StatusSuspended
	delegated := map[string]any{"sub": "backend"}

	for _, tc := range []struct {
		name     string
		claims   map[string]any
		users    *mockUserRepo
		session  error
		wantUser bool
		wantErr  error
	}{
		{"a client's own token has no person", map[string]any{"sub_type": "client", "sub": "app"}, &mockUserRepo{}, nil, false, nil},
		{"a service's own token has no person", map[string]any{"sub_type": "service", "sub": "files"}, &mockUserRepo{}, nil, false, nil},
		{"device token, active", map[string]any{"sub_type": "device", "sub": "sub-1"}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, nil, true, nil},
		{"device token, suspended", map[string]any{"sub_type": "device", "sub": "sub-1"}, &mockUserRepo{findBySubAndClientIDFn: find(suspended, nil)}, nil, false, errTokenSubjectEnded},
		{"device token, deleted", map[string]any{"sub_type": "device", "sub": "gone"}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, nil, false, errTokenSubjectEnded},
		{"a device token's sub is never read as a user id", map[string]any{"sub_type": "device", "sub": userUUID.String()}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil), findByUUIDAndTenantIDFn: byUUID(active)}, nil, false, errTokenSubjectEnded},
		{"the user cannot be read", map[string]any{"sub_type": "ciba", "sub": "sub-1"}, &mockUserRepo{findBySubAndClientIDFn: find("", down)}, nil, false, down},
		{"browser token, session live", map[string]any{"sub": "sub-1", "sid": sid.String()}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, nil, true, nil},
		{"browser token, session over", map[string]any{"sub": "sub-1", "sid": sid.String()}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, apperror.NewUnauthorized("revoked"), false, errTokenSubjectEnded},
		{"browser token, session unreadable", map[string]any{"sub": "sub-1", "sid": sid.String()}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, down, false, down},
		{"browser token, malformed session", map[string]any{"sub": "sub-1", "sid": "x"}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, nil, false, errTokenSubjectEnded},
		{"delegated token names the user by id", map[string]any{"act": delegated, "sub": userUUID.String()}, &mockUserRepo{findByUUIDAndTenantIDFn: byUUID(active)}, nil, true, nil},
		{"delegated token, suspended", map[string]any{"act": delegated, "sub": userUUID.String()}, &mockUserRepo{findByUUIDAndTenantIDFn: byUUID(suspended)}, nil, false, errTokenSubjectEnded},
		{"delegated token, not an id", map[string]any{"act": delegated, "sub": "sub-1"}, &mockUserRepo{findByUUIDAndTenantIDFn: byUUID(active)}, nil, false, errTokenSubjectEnded},
		{"exchanged token keeps the sub", map[string]any{"sub_type": "exchange", "sub": "sub-1"}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil)}, nil, true, nil},
		{"exchanged from a delegated token", map[string]any{"sub_type": "exchange", "sub": userUUID.String()}, &mockUserRepo{findBySubAndClientIDFn: find(active, nil), findByUUIDAndTenantIDFn: byUUID(active)}, nil, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.claims["client_id"] = "app"
			user, err := liveTokenSubject(context.Background(), tc.users, &fakeSessionValidator{err: tc.session}, tc.claims, 3)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantUser, user != nil)
		})
	}
}

// An app drops the user when a token is inactive or a grant is refused, so an
// outage must not look like either (PLT-054).
func TestTokenSubject_OutageIsNotARefusal(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	unreadable := &mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) { return nil, errors.New("connection refused") }}

	t.Run("introspection", func(t *testing.T) {
		tok, err := jwt.GenerateAccessToken("user-sub", "openid", "https://auth.example.com", "my-client", "my-client", "default-provider")
		require.NoError(t, err)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{}, unreadable, &mockUserIdentityRepo{}, &mockAuthEventService{})
		_, oerr := svc.IntrospectAsClient(ctx, OAuthIntrospectRequestDTO{Token: tok}, "my-client")
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})

	t.Run("token exchange", func(t *testing.T) {
		db, mock := newMockDB(t)
		expectTokenExchangeClientLookup(mock)
		_, oerr := newOAuthTokenExchangeSvc(db, unreadable, &mockAuthEventService{}).Exchange(ctx, OAuthTokenExchangeRequestDTO{
			SubjectToken: exchangeSubjectToken(t, nil), SubjectTokenType: tokenTypeAccessToken,
		}, OAuthClientCredentials{ClientID: "my-client"})
		require.NotNil(t, oerr)
		assert.Equal(t, "server_error", oerr.Code)
	})
}

// A machine's token stays a machine's after an exchange: labelled "exchange" it
// would be taken for a person nobody can find, and labelled "service" it would
// be let in to gRPC.
func TestTokenExchange_MachineSubjectStaysAMachine(t *testing.T) {
	initTestJWTKeysService(t)
	db, mock := newMockDB(t)
	expectTokenExchangeClientLookup(mock)
	res, oerr := newOAuthTokenExchangeSvc(db, &mockUserRepo{}, &mockAuthEventService{}).Exchange(context.Background(), OAuthTokenExchangeRequestDTO{
		SubjectToken: exchangeSubjectToken(t, &jwt.AccessTokenOptions{SubjectType: subjectTypeService}), SubjectTokenType: tokenTypeAccessToken,
	}, OAuthClientCredentials{ClientID: "my-client"})
	require.Nil(t, oerr)
	claims, err := jwt.ValidateTokenWithContext(context.Background(), res.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, subjectTypeClient, claims["sub_type"])
}
