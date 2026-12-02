package idp

import (
	"context"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/stretchr/testify/require"
)

// IDP-015: /federation/token is off unless the provider opts in, and one
// upstream ID token is exchanged at most once.
func TestFederationService_ExchangeExternalToken_OptInAndReplay(t *testing.T) {
	req := FederationTokenRequestDTO{ProviderIdentifier: "idp-1", ExternalToken: "upstream-id-token", ClientID: "app"}

	t.Run("provider without allow_token_exchange is forbidden", func(t *testing.T) {
		stubOIDCClaims(t, map[string]interface{}{"sub": "s"})
		idp := activeOIDCProvider("idp-1")
		idp.AllowTokenExchange = false
		svc := &federationService{samlStore: newFakeSAMLStore(), idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		var forbidden *apperror.ForbiddenError
		require.ErrorAs(t, err, &forbidden)
	})

	t.Run("a replayed token is refused", func(t *testing.T) {
		// No sub: the first call is burned and then stops; the second never gets
		// past the replay check.
		stubOIDCClaims(t, map[string]interface{}{"exp": float64(time.Now().Add(time.Hour).Unix())})
		idp := activeOIDCProvider("idp-1")
		svc := &federationService{samlStore: newFakeSAMLStore(), idpRepo: &mockIdentityProviderRepo{
			findByIdentifierFn: func(string) (*IdentityProvider, error) { return idp, nil },
		}}
		_, err := svc.ExchangeExternalToken(context.Background(), req)
		require.ErrorContains(t, err, "missing 'sub'")
		_, err = svc.ExchangeExternalToken(context.Background(), req)
		require.ErrorContains(t, err, "already been exchanged")
	})
}
