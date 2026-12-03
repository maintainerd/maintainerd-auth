package oauth

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	authv1 "github.com/maintainerd/maintainerd-auth/internal/platform/gen/go/maintainerd/auth"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// introspectCallerRows is a confidential resource-server client that
// authenticates with testM2MSecret (RFC 7662 §2.1 requires client auth).
func introspectCallerRows(t *testing.T) *sqlmock.Rows {
	t.Helper()
	return sqlmock.NewRows([]string{
		"client_id", "client_uuid", "tenant_id", "client_type", "identifier", "secret_hash", "status", "token_endpoint_auth_method",
	}).AddRow(10, uuid.New(), 1, "m2m", "my-client", testM2MSecretHash(t), "active", "client_secret_post")
}

// TOK-007: introspection works for a resource server authenticated as a client,
// and reports only access tokens as active.
func TestOAuthTokenService_IntrospectAsClient(t *testing.T) {
	initTestJWTKeysService(t)
	ctx := context.Background()
	introspect := func(t *testing.T, token string) *OAuthIntrospectResponseDTO {
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{},
			&mockUserRepo{}, &mockUserIdentityRepo{}, &mockAuthEventService{})
		result, oerr := svc.IntrospectAsClient(ctx, OAuthIntrospectRequestDTO{Token: token}, "my-client")
		require.Nil(t, oerr)
		return result
	}

	t.Run("access token of the caller is active", func(t *testing.T) {
		tok, err := jwt.GenerateAccessToken("user-sub", "openid", "https://auth.example.com", "my-client", "my-client", "default-provider")
		require.NoError(t, err)
		result := introspect(t, tok)
		assert.True(t, result.Active)
		assert.Equal(t, "Bearer", result.TokenType)
		assert.Equal(t, "user-sub", result.Sub)
	})

	t.Run("the response carries cnf, tenant_id and permissions", func(t *testing.T) {
		tok, err := jwt.GenerateAccessTokenWithOptionsContext(ctx, "user-sub", "openid", "https://auth.example.com", "my-client", "my-client", "default-provider",
			&jwt.AccessTokenOptions{DPoPThumbprint: "thumb", TenantUUID: "tenant-uuid", ExtraClaims: map[string]any{"permissions": []string{"orders:read"}}})
		require.NoError(t, err)
		result := introspect(t, tok)
		require.True(t, result.Active)
		assert.Equal(t, map[string]any{"jkt": "thumb"}, result.Cnf)
		assert.Equal(t, "tenant-uuid", result.TenantID)
		assert.Equal(t, []string{"orders:read"}, result.Permissions)
	})

	// TOK-020: introspection agrees with the request path about the session.
	t.Run("a token whose session ended is inactive", func(t *testing.T) {
		sid := uuid.New()
		tok, err := jwt.GenerateAccessTokenWithOptionsContext(ctx, "user-sub", "openid", "https://auth.example.com", "my-client", "my-client", "default-provider",
			&jwt.AccessTokenOptions{SessionID: sid.String()})
		require.NoError(t, err)
		db, mock := newMockDB(t)
		expectClientLookup(mock, mockClientRows())
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{},
			&mockUserRepo{findBySubAndClientIDFn: func(string, string) (*User, error) { return &User{UserID: 9}, nil }},
			&mockUserIdentityRepo{}, &mockAuthEventService{})
		validator := &fakeSessionValidator{err: apperror.NewUnauthorized("session has been revoked")}
		svc.(*oauthTokenService).sessionValidator = validator
		result, oerr := svc.IntrospectAsClient(ctx, OAuthIntrospectRequestDTO{Token: tok}, "my-client")
		require.Nil(t, oerr)
		assert.False(t, result.Active)
		assert.Equal(t, []uuid.UUID{sid}, validator.touched)
	})

	t.Run("an ID token is never an active access token", func(t *testing.T) {
		tok, err := jwt.GenerateIDTokenWithContext(ctx, "user-sub", "https://auth.example.com", "my-client", "default-provider", &jwt.UserProfile{}, "", nil)
		require.NoError(t, err)
		assert.False(t, introspect(t, tok).Active)
	})
}

// TOK-007: client_id is public, so a public client cannot introspect.
func TestOAuthTokenService_Introspect_PublicClientRefused(t *testing.T) {
	db, mock := newMockDB(t)
	expectClientLookup(mock, mockClientRows()) // SPA, token_endpoint_auth_method none
	svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{},
		&mockUserRepo{}, &mockUserIdentityRepo{}, &mockAuthEventService{})
	_, oerr := svc.Introspect(context.Background(), OAuthIntrospectRequestDTO{Token: "x"}, OAuthClientCredentials{ClientID: "my-client"})
	require.NotNil(t, oerr)
	assert.Equal(t, "invalid_client", oerr.Code)
}

// TOK-007: the gRPC handler introspects as the client of the verified bearer;
// it used to pass no client, so client authentication failed every time.
func TestOAuthIntrospectionGRPCHandler_UsesVerifiedCallerClient(t *testing.T) {
	var gotClient string
	svc := &testOAuthTokenService{introspectFn: func(_ context.Context, _ OAuthIntrospectRequestDTO, creds OAuthClientCredentials) (*OAuthIntrospectResponseDTO, *apperror.OAuthError) {
		gotClient = creds.ClientID
		if creds.ClientID == "" {
			return nil, apperror.NewOAuthInvalidClient("client_id is required")
		}
		return &OAuthIntrospectResponseDTO{Active: true}, nil
	}}
	ctx := middleware.ContextWithJWTClaims(context.Background(), &middleware.JWTClaims{ClientID: "billing-api"})
	res, err := NewOAuthIntrospectionGRPCHandler(svc).Introspect(ctx, &authv1.IntrospectRequest{Token: "tok"})
	require.NoError(t, err)
	assert.True(t, res.Active)
	assert.Equal(t, "billing-api", gotClient)
}
