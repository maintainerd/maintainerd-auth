package idp

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-015: /federation/token is usable only by a client whose connection to
// the provider allows token exchange, and a confidential client must prove it
// is that client.
func TestFederationService_ExchangeExternalToken_PerClientGrant(t *testing.T) {
	hash, err := security.HashClientSecret(context.Background(), "s3cret")
	require.NoError(t, err)
	confidential := &TokenExchangeGrant{AllowTokenExchange: true, TokenEndpointAuthMethod: "client_secret_basic", SecretHash: &hash}

	run := func(t *testing.T, grant *TokenExchangeGrant, secret string) error {
		t.Helper()
		// An unknown identity with JIT off: once the client is accepted the
		// exchange stops at the JIT gate, which proves the grant check passed.
		stubOIDCClaims(t, map[string]interface{}{"sub": "external-sub"})
		gdb, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{
			samlStore: newFakeSAMLStore(),
			db:        gdb,
			idpRepo: &mockIdentityProviderRepo{
				findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
			},
			userIdentityRepo: &mockFederationUserIdentityRepo{},
			userRepo:         &mockUserRepo{},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(string, string) (*Client, error) { return federationClient(), nil },
				findTokenExchangeGrantFn: func(clientID, provider string) (*TokenExchangeGrant, error) {
					assert.Equal(t, "app", clientID)
					assert.Equal(t, "idp-1", provider)
					return grant, nil
				},
			},
		}
		_, err := svc.ExchangeExternalToken(context.Background(), FederationTokenRequestDTO{
			ProviderIdentifier: "idp-1", ExternalToken: "tok-" + secret + time.Now().String(), ClientID: "app", ClientSecret: secret,
		})
		return err
	}

	t.Run("a connection without the permission is forbidden", func(t *testing.T) {
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, run(t, &TokenExchangeGrant{TokenEndpointAuthMethod: "none"}, ""), &forbidden)
	})

	t.Run("a client not connected to the provider is forbidden", func(t *testing.T) {
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, run(t, nil, ""), &forbidden)
	})

	t.Run("a confidential client without its secret is refused", func(t *testing.T) {
		var unauthorized *apperror.UnauthorizedError
		require.ErrorAs(t, run(t, confidential, ""), &unauthorized)
		require.ErrorAs(t, run(t, confidential, "wrong"), &unauthorized)
	})

	t.Run("a confidential client with its secret is accepted", func(t *testing.T) {
		assert.ErrorContains(t, run(t, confidential, "s3cret"), "JIT provisioning is disabled")
	})

	t.Run("a permitted public client is accepted", func(t *testing.T) {
		assert.ErrorContains(t, run(t, &TokenExchangeGrant{AllowTokenExchange: true, TokenEndpointAuthMethod: "none"}, ""), "JIT provisioning is disabled")
	})

	t.Run("the previous secret works only inside its grace period", func(t *testing.T) {
		old, err := security.HashClientSecret(context.Background(), "old")
		require.NoError(t, err)
		future, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
		g := TokenExchangeGrant{TokenEndpointAuthMethod: "client_secret_post", SecretHash: &hash, PreviousSecretHash: &old}
		g.PreviousSecretExpiresAt = &future
		assert.True(t, g.authenticates("old", time.Now()))
		g.PreviousSecretExpiresAt = &past
		assert.False(t, g.authenticates("old", time.Now()))
		assert.False(t, (&TokenExchangeGrant{TokenEndpointAuthMethod: "private_key_jwt"}).authenticates("anything", time.Now()))
	})
}
