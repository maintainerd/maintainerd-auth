package idp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

func TestFederationService_ResolveBrokerProvider(t *testing.T) {
	mkProvider := func(config string) *IdentityProvider {
		idp := activeOIDCProvider("google")
		setIDPConfigJSON(idp, datatypes.JSON(config))
		return idp
	}
	svcWith := func(idp *IdentityProvider, findErr error) *federationService {
		return &federationService{idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, findErr },
		}}
	}

	t.Run("explicit authorization_endpoint", func(t *testing.T) {
		svc := svcWith(mkProvider(`{"client_id":"upstream","authorization_endpoint":"https://idp.example.com/authorize","token_endpoint":"https://idp.example.com/token","scopes":["openid","email"]}`), nil)
		info, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.NoError(t, err)
		assert.Equal(t, "https://idp.example.com/authorize", info.AuthorizationEndpoint)
		assert.Equal(t, "upstream", info.ClientID)
		assert.Equal(t, []string{"openid", "email"}, info.Scopes)
	})

	t.Run("discovery fallback", func(t *testing.T) {
		orig := idpOIDCDiscover
		idpOIDCDiscover = func(context.Context, string) (string, string, error) {
			return "https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token", nil
		}
		t.Cleanup(func() { idpOIDCDiscover = orig })
		svc := svcWith(mkProvider(`{"client_id":"upstream","issuer":"https://accounts.google.com"}`), nil)
		info, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.NoError(t, err)
		assert.Equal(t, "https://accounts.google.com/o/oauth2/v2/auth", info.AuthorizationEndpoint)
	})

	t.Run("discovery error", func(t *testing.T) {
		orig := idpOIDCDiscover
		idpOIDCDiscover = func(context.Context, string) (string, string, error) {
			return "", "", errors.New("discovery failed")
		}
		t.Cleanup(func() { idpOIDCDiscover = orig })
		svc := svcWith(mkProvider(`{"client_id":"upstream","issuer":"https://accounts.google.com"}`), nil)
		_, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.Error(t, err)
	})

	t.Run("missing client_id", func(t *testing.T) {
		svc := svcWith(mkProvider(`{"issuer":"https://idp.example.com"}`), nil)
		_, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.Error(t, err)
	})

	t.Run("missing endpoint and issuer", func(t *testing.T) {
		svc := svcWith(mkProvider(`{"client_id":"upstream"}`), nil)
		_, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.Error(t, err)
	})

	t.Run("provider not found", func(t *testing.T) {
		svc := svcWith(nil, nil)
		_, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.Error(t, err)
	})

	t.Run("inactive provider", func(t *testing.T) {
		idp := mkProvider(`{"client_id":"upstream","issuer":"https://idp.example.com"}`)
		idp.Status = "inactive"
		svc := svcWith(idp, nil)
		_, err := svc.ResolveBrokerProvider(context.Background(), "google")
		require.Error(t, err)
	})
}
