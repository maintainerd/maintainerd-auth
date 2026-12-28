package client

import (
	"context"
	"errors"
	"testing"

	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientService_GetPublicConsoleByTenantIdentifier(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		identifier := "console-client"
		clientRepo := &mockClientRepo{
			findSystemByTenantIdentifierNameFn: func(tenantIdentifier, name string) (*Client, error) {
				assert.Equal(t, "acme", tenantIdentifier)
				assert.Equal(t, shared.SystemClientNameAuthConsole, name)
				return &Client{
					Name:        shared.SystemClientNameAuthConsole,
					DisplayName: "Maintainerd Auth Console",
					ClientType:  shared.ClientTypeSPA,
					Identifier:  &identifier,
					Status:      shared.StatusActive,
					Tenant:      &Tenant{Name: "acme"},
				}, nil
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})

		result, err := svc.(*clientService).GetPublicConsoleByTenantIdentifier(context.Background(), " acme ")

		require.NoError(t, err)
		assert.Equal(t, identifier, result.ClientID)
		assert.Equal(t, "acme", result.TenantIdentifier)
	})

	t.Run("missing client returns not found", func(t *testing.T) {
		svc := buildClientService(t, &mockClientRepo{}, &mockIdentityProviderReader{}, &mockActorReader{})

		result, err := svc.(*clientService).GetPublicConsoleByTenantIdentifier(context.Background(), "acme")

		require.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestClientService_GetPublicIdentityByTenantIdentifier(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		identifier := "identity-client"
		clientRepo := &mockClientRepo{
			findSystemByTenantIdentifierNameFn: func(tenantIdentifier, name string) (*Client, error) {
				assert.Equal(t, "acme", tenantIdentifier)
				assert.Equal(t, shared.SystemClientNameAuthIdentity, name)
				return &Client{
					Name:        shared.SystemClientNameAuthIdentity,
					DisplayName: "Maintainerd Auth Identity",
					ClientType:  shared.ClientTypeSPA,
					Identifier:  &identifier,
					Status:      shared.StatusActive,
					Tenant:      &Tenant{Name: "acme"},
				}, nil
			},
		}
		svc := buildClientService(t, clientRepo, &mockIdentityProviderReader{}, &mockActorReader{})

		result, err := svc.(*clientService).GetPublicIdentityByTenantIdentifier(context.Background(), " acme ")

		require.NoError(t, err)
		assert.Equal(t, identifier, result.ClientID)
		assert.Equal(t, "acme", result.TenantIdentifier)
	})

	t.Run("missing client returns not found", func(t *testing.T) {
		svc := buildClientService(t, &mockClientRepo{}, &mockIdentityProviderReader{}, &mockActorReader{})

		result, err := svc.(*clientService).GetPublicIdentityByTenantIdentifier(context.Background(), "acme")

		require.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestClientService_IsManagementClient(t *testing.T) {
	tests := []struct {
		name   string
		repoFn func(string) (*Client, error)
		input  string
		want   bool
	}{
		{
			name: "auth-console system client is a management client",
			repoFn: func(string) (*Client, error) {
				return &Client{Name: shared.SystemClientNameAuthConsole, IsSystem: true}, nil
			},
			input: "id",
			want:  true,
		},
		{
			name: "non-system client named auth-console is rejected",
			repoFn: func(string) (*Client, error) {
				return &Client{Name: shared.SystemClientNameAuthConsole, IsSystem: false}, nil
			},
			input: "id",
			want:  false,
		},
		{
			name: "other system client is rejected",
			repoFn: func(string) (*Client, error) {
				return &Client{Name: shared.SystemClientNameAuthIdentity, IsSystem: true}, nil
			},
			input: "id",
			want:  false,
		},
		{
			name:   "client not found is rejected",
			repoFn: func(string) (*Client, error) { return nil, nil },
			input:  "id",
			want:   false,
		},
		{
			name:   "repo error is rejected",
			repoFn: func(string) (*Client, error) { return nil, errors.New("db error") },
			input:  "id",
			want:   false,
		},
		{
			name: "empty identifier is rejected without a lookup",
			repoFn: func(string) (*Client, error) {
				t.Fatalf("repo must not be queried for an empty identifier")
				return nil, nil
			},
			input: "  ",
			want:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &clientService{clientRepo: &mockClientRepo{findByIdentifierFn: tc.repoFn}}
			assert.Equal(t, tc.want, s.IsManagementClient(context.Background(), tc.input))
		})
	}
}

func TestClientService_IsDeletedClient(t *testing.T) {
	for name, tc := range map[string]struct {
		client *Client
		err    error
		want   bool
	}{
		"gone":          {want: true},
		"exists":        {client: &Client{}},
		"lookup failed": {err: errors.New("db down")},
	} {
		t.Run(name, func(t *testing.T) {
			s := &clientService{clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return tc.client, tc.err }}}
			assert.Equal(t, tc.want, s.IsDeletedClient(context.Background(), "id"))
		})
	}
}
