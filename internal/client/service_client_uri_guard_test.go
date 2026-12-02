package client

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/config"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// uriGuardSvc builds a service whose client lookup returns c and whose URI repo
// fails the test on any write, so a refused mutation is also proven write-free.
func uriGuardSvc(t *testing.T, c *Client) ClientService {
	t.Helper()
	gormDB, mock := newMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectRollback()
	uriRepo := &mockClientURIRepo{
		createOrUpdateFn: func(*ClientURI) (*ClientURI, error) {
			t.Fatal("a refused URI write must not reach the repository")
			return nil, nil
		},
		deleteByUUIDAndTenantIDFn: func(string, int64) error {
			t.Fatal("a refused URI delete must not reach the repository")
			return nil
		},
		findByUUIDAndTenantIDFn: func(string, int64) (*ClientURI, error) {
			return &ClientURI{ClientID: c.ClientID, TenantID: c.TenantID}, nil
		},
	}
	clientRepo := &mockClientRepo{
		findByUUIDAndTenantIDFn: func(uuid.UUID, int64) (*Client, error) { return c, nil },
	}
	return NewClientService(gormDB, clientRepo, uriRepo, &mockIdentityProviderRepo{},
		&mockPermissionRepo{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleRepo{},
		&mockAPIRepo{}, actorUserRepo(c.TenantID), &mockTenantRepo{}, nil, nil)
}

// TEN-006: the seeded auth-console / auth-identity clients skip consent, so a
// redirect URI added to them sends a management-plane code wherever the editor
// chose. Their URIs are written only by the seeder and setup.
func TestClientService_SystemClientURIsAreReadOnly(t *testing.T) {
	ctx := context.Background()
	system := &Client{ClientID: 1, TenantID: 1, IsSystem: true, ClientType: shared.ClientTypeSPA, Name: shared.SystemClientNameAuthConsole}

	_, err := uriGuardSvc(t, system).CreateURI(ctx, uuid.New(), 1, "https://attacker.example/cb", shared.ClientURITypeRedirect, uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system client")

	_, err = uriGuardSvc(t, system).UpdateURI(ctx, uuid.New(), 1, uuid.New(), "https://attacker.example/cb", shared.ClientURITypeRedirect, uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system client")

	_, err = uriGuardSvc(t, system).DeleteURI(ctx, uuid.New(), 1, uuid.New(), uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "system client")
}

// TEN-022 / TEN-012: origin_uri and login_uri had no runtime effect, and a
// cors_origin_uri that is not an origin never matched. All are refused on the
// service path, which gRPC reaches without the REST DTO.
func TestClientService_URIWriteValidation(t *testing.T) {
	ctx := context.Background()
	spa := &Client{ClientID: 1, TenantID: 1, ClientType: shared.ClientTypeSPA}

	for _, tc := range []struct{ uri, uriType string }{
		{"https://app.example.com", shared.ClientURITypeOrigin},
		{"https://app.example.com/login", shared.ClientURITypeLogin},
		{"https://app.example.com/callback", shared.ClientURITypeCORSOrigin},
		{"*", shared.ClientURITypeCORSOrigin},
		{"null", shared.ClientURITypeCORSOrigin},
	} {
		_, err := uriGuardSvc(t, spa).CreateURI(ctx, uuid.New(), 1, tc.uri, tc.uriType, uuid.New())
		assert.Error(t, err, "create %s %q", tc.uriType, tc.uri)
		_, err = uriGuardSvc(t, spa).UpdateURI(ctx, uuid.New(), 1, uuid.New(), tc.uri, tc.uriType, uuid.New())
		assert.Error(t, err, "update %s %q", tc.uriType, tc.uri)
	}
}

// TEN-014: the operator-typed domain alone must not make a client first-party;
// its redirect URIs decide where its tokens go.
func TestClientService_IsFirstPartyClient(t *testing.T) {
	orig := config.AppPublicHostname
	config.AppPublicHostname = "auth.example.com"
	t.Cleanup(func() { config.AppPublicHostname = orig })

	domain := "console.example.com"
	tests := []struct {
		name      string
		domain    *string
		redirects []string
		want      bool
	}{
		{"same-site domain and redirects", &domain, []string{"https://console.example.com/auth/callback"}, true},
		{"same-site domain, off-site redirect", &domain, []string{"https://console.example.com/cb", "https://partner.example/cb"}, false},
		{"same-site domain, no redirects", &domain, nil, false},
		{"no domain", nil, []string{"https://console.example.com/cb"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &clientService{
				clientRepo: &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
					return &Client{ClientID: 7, TenantID: 1, Domain: tc.domain}, nil
				}},
				clientURIRepo: &mockClientURIRepo{findByClientIDAndTypeFn: func(clientID int64, uriType string, _ int64) ([]ClientURI, error) {
					require.Equal(t, int64(7), clientID)
					require.Equal(t, shared.ClientURITypeRedirect, uriType)
					out := make([]ClientURI, 0, len(tc.redirects))
					for _, u := range tc.redirects {
						out = append(out, ClientURI{URI: u, Type: uriType})
					}
					return out, nil
				}},
			}
			assert.Equal(t, tc.want, s.IsFirstPartyClient(context.Background(), "client-id"))
		})
	}
}
