package oauth

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TST-012: a client_credentials request with a validated DPoP proof gets a
// DPoP-bound token (token_type DPoP, cnf.jkt = the proof key's thumbprint),
// as on every other grant. It used to be a plain Bearer token, so the proof
// bound nothing and a dpop_required client held an unbound credential.
func TestClientCredentials_DPoPProofBindsTheToken(t *testing.T) {
	run := func(t *testing.T, thumbprint string) (*OAuthTokenResult, map[string]any) {
		t.Helper()
		initTestJWTKeysService(t)
		db, mock := newMockDB(t)
		expectClientLookup(mock, sqlmock.NewRows([]string{
			"client_id", "client_uuid", "tenant_id", "name", "client_type", "domain", "identifier", "secret_hash", "status",
			"token_endpoint_auth_method", "grant_types", "response_types", "allowed_scopes",
		}).AddRow(10, uuid.New(), 1, "m2m-client", "m2m", "https://auth.example.com", "m2m-client", testM2MSecretHash(t), "active",
			"client_secret_basic", `{client_credentials}`, `{}`, `{api:read}`))
		svc := newOAuthTokenSvc(db, &mockClientRepo{}, &mockOAuthAuthCodeRepo{}, &mockOAuthRefreshTokenRepo{}, &mockUserRepo{},
			&mockUserIdentityRepo{}, &mockAuthEventService{})

		res, oerr := svc.Exchange(context.Background(), OAuthTokenRequestDTO{GrantType: "client_credentials", DPoPThumbprint: thumbprint},
			OAuthClientCredentials{ClientID: "m2m-client", ClientSecret: testM2MSecret})
		require.Nil(t, oerr)
		claims, err := jwt.ValidateTokenWithContext(context.Background(), res.AccessToken)
		require.NoError(t, err)
		return res, claims
	}

	t.Run("with a proof", func(t *testing.T) {
		res, claims := run(t, "jkt-of-the-proof-key")
		assert.Equal(t, "DPoP", res.TokenType)
		assert.Equal(t, map[string]any{"jkt": "jkt-of-the-proof-key"}, claims["cnf"])
		assert.Equal(t, jwt.TokenTypeDPoP, claims["token_type"])
	})
	t.Run("without a proof", func(t *testing.T) {
		res, claims := run(t, "")
		assert.Equal(t, "Bearer", res.TokenType)
		assert.Nil(t, claims["cnf"])
	})
}
