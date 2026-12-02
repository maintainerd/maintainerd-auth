package idp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IDP-032: HRD never routes a client's user into a provider that is inactive
// or not connected to that client; it falls back to the tenant default.
func TestFederationService_HomeRealmDiscoveryByClient_OnlyUsableProviders(t *testing.T) {
	newSvc := func(status string, connected bool) *federationService {
		return &federationService{
			idpRepo: &mockIdentityProviderRepo{
				findByIDFn: func(any, ...string) (*IdentityProvider, error) {
					return &IdentityProvider{Identifier: "okta", Status: status}, nil
				},
				findDefaultByTenantIDFn: func(int64) (*IdentityProvider, error) {
					return &IdentityProvider{Identifier: "default-idp", Status: "active"}, nil
				},
			},
			emailDomainRepo: &mockIdentityProviderEmailDomainRepo{
				findByTenantAndDomainFn: func(int64, string) (*IdentityProviderEmailDomain, error) {
					return &IdentityProviderEmailDomain{IdentityProviderID: 7}, nil
				},
			},
			clientRepo: &mockClientRepo{
				findByClientIDAndIdentityProviderFn: func(clientID, idp string) (*Client, error) {
					if idp == "" || connected {
						return federationClient(), nil
					}
					return nil, nil
				},
			},
		}
	}
	cases := []struct {
		name      string
		status    string
		connected bool
		want      string
	}{
		{"active and connected", "active", true, "okta"},
		{"inactive falls back", "inactive", true, "default-idp"},
		{"not connected to the client falls back", "active", false, "default-idp"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := newSvc(tc.status, tc.connected).HomeRealmDiscoveryByClient(context.Background(), "app", "user@corp.com")
			require.NoError(t, err)
			assert.Equal(t, tc.want, res.ProviderIdentifier)
		})
	}
}
