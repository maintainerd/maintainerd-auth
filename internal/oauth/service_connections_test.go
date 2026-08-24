package oauth

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// surfaceClient builds a system client with the shape SetupService.EnsureConsoleClient
// actually registers: a public SPA with no credential, authorization_code + PKCE.
// The connection/authorize gate reads exactly these three fields, so a fixture
// that omits them would be allowed or refused for the wrong reason.
func surfaceClient(id int64, name string) *Client {
	return &Client{
		ClientID:                id,
		Name:                    name,
		Status:                  shared.StatusActive,
		IsSystem:                true,
		ClientType:              shared.ClientTypeSPA,
		TokenEndpointAuthMethod: TokenAuthMethodNone,
		GrantTypes:              pq.StringArray{GrantTypeAuthorizationCode, GrantTypeRefreshToken},
	}
}

func TestOAuthConnectionsService_ListConnections(t *testing.T) {
	ctx := context.Background()

	t.Run("client lookup error", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return nil, errors.New("db error") }}, nil, nil)
		_, err := svc.ListConnections(ctx, "my-client")
		require.Error(t, err)
	})

	t.Run("unknown client", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) { return nil, nil }}, nil, nil)
		_, err := svc.ListConnections(ctx, "my-client")
		require.Error(t, err)
	})

	// A CONFIDENTIAL system client must be refused however it is named. This is the
	// security half of the capability gate: internal M2M clients authenticate with
	// a credential and have no login page, so exposing their connection list would
	// leak the tenant's configured providers to a surface that never renders them.
	// Named deliberately like a console to prove the gate reads the client's SHAPE
	// and not its name.
	t.Run("confidential system client is rejected however it is named", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return &Client{
				ClientID: 1, Name: "maintainerd-console", Status: shared.StatusActive, IsSystem: true,
				ClientType:              shared.ClientTypeM2M,
				TokenEndpointAuthMethod: TokenAuthMethodSecretBasic,
				GrantTypes:              pq.StringArray{GrantTypeClientCredentials},
			}, nil
		}}, nil, nil)
		_, err := svc.ListConnections(ctx, "my-client")
		require.Error(t, err)
		// Rejected at the client gate, so the connections query is never reached.
		assert.Contains(t, err.Error(), "unknown or inactive client")
	})

	// An SPA that cannot run a redirect flow is not a login surface either — all
	// three conditions have to hold, so dropping any one must still refuse.
	t.Run("public SPA without authorization_code is rejected", func(t *testing.T) {
		db, _ := newMockDB(t)
		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return &Client{
				ClientID: 2, Name: "odd-spa", Status: shared.StatusActive, IsSystem: true,
				ClientType:              shared.ClientTypeSPA,
				TokenEndpointAuthMethod: TokenAuthMethodNone,
				GrantTypes:              pq.StringArray{GrantTypeRefreshToken},
			}, nil
		}}, nil, nil)
		_, err := svc.ListConnections(ctx, "my-client")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown or inactive client")
	})

	// THE BUG THIS GATE HAD. A console provisioned by another service through
	// SetupService.EnsureConsoleClient carries a name auth has never heard of —
	// core registers `maintainerd-console`. The old gate compared against auth's
	// own two seed names, so it refused every such console at /authorize and on
	// its connection list, and operators could not sign in to a console the
	// platform had just finished registering for them.
	t.Run("a console registered by another service is allowed", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*enabled = \$2`).
			WithArgs(int64(30), true).
			WillReturnRows(sqlmock.NewRows([]string{"client_identity_provider_id"}))

		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return surfaceClient(30, "maintainerd-console"), nil
		}}, nil, nil)

		result, err := svc.ListConnections(ctx, "my-client")
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// The identity app is the hosted login page: it must be able to list the
	// providers it renders. Regression guard — it was previously rejected as a
	// system client, so its own login form silently showed no provider buttons.
	t.Run("auth-identity system client is allowed", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*enabled = \$2`).
			WithArgs(int64(20), true).
			WillReturnRows(sqlmock.NewRows([]string{"client_identity_provider_id"}))

		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return surfaceClient(20, shared.SystemClientNameAuthIdentity), nil
		}}, nil, nil)

		result, err := svc.ListConnections(ctx, "my-client")
		require.NoError(t, err)
		assert.NotNil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("auth-console system client enables password", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*enabled = \$2`).
			WithArgs(int64(10), true).
			WillReturnRows(sqlmock.NewRows([]string{"client_identity_provider_id"}))

		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return surfaceClient(10, shared.SystemClientNameAuthConsole), nil
		}}, nil, nil)

		result, err := svc.ListConnections(ctx, "my-client")
		require.NoError(t, err)
		assert.True(t, result.PasswordEnabled)
		assert.Empty(t, result.Connections)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("connection query error", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers"`).WillReturnError(errors.New("db error"))
		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return &Client{ClientID: 10, Status: shared.StatusActive}, nil
		}}, nil, nil)
		_, err := svc.ListConnections(ctx, "my-client")
		require.Error(t, err)
	})

	t.Run("system enables password, social becomes button, inactive idp skipped", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectQuery(`SELECT \* FROM "client_identity_providers" WHERE.*client_id = \$1.*enabled = \$2`).
			WithArgs(int64(10), true).
			WillReturnRows(sqlmock.NewRows([]string{
				"client_identity_provider_id", "client_identity_provider_uuid", "client_id",
				"identity_provider_id", "is_default", "enabled", "display_order",
			}).
				AddRow(1, uuid.New(), 10, 100, true, true, 0).
				AddRow(2, uuid.New(), 10, 101, false, true, 1).
				AddRow(3, uuid.New(), 10, 102, false, true, 2))
		mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
			WillReturnRows(sqlmock.NewRows([]string{
				"identity_provider_id", "identity_provider_uuid", "tenant_id", "name", "display_name",
				"provider", "provider_type", "identifier", "status", "is_default", "is_system", "allow_registration",
			}).
				AddRow(100, uuid.New(), 1, "maintainerd", "Built-in", "maintainerd", shared.IDPTypeSystem, "sys-idp", shared.StatusActive, true, true, true).
				AddRow(101, uuid.New(), 1, "google", "Google", "google", "social", "google-idp", shared.StatusActive, false, false, true).
				AddRow(102, uuid.New(), 1, "facebook", "Facebook", "facebook", "social", "fb-idp", shared.StatusInactive, false, false, true))
		svc := NewOAuthConnectionsService(db, &mockClientRepo{findByIdentifierFn: func(string) (*Client, error) {
			return &Client{ClientID: 10, Status: shared.StatusActive}, nil
		}}, nil, nil)

		result, err := svc.ListConnections(ctx, "my-client")
		require.NoError(t, err)
		assert.True(t, result.PasswordEnabled)
		require.Len(t, result.Connections, 1)
		assert.Equal(t, "google-idp", result.Connections[0].Identifier)
		assert.Equal(t, "Google", result.Connections[0].DisplayName)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

/* Test removed: registrationFlow method no longer exists */
