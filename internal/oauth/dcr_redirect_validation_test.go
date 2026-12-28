package oauth

import (
	"context"
	"errors"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// registerTxDB is a sqlmock DB for DCR, whose client + URIs are written in one
// transaction.
func registerTxDB(t *testing.T) *gorm.DB {
	db, _ := registerTxDBMock(t)
	return db
}

// registerTxDBMock expects the registration transaction: the tenant's built-in
// identity provider is looked up and connected to the new client (TEN-013).
func registerTxDBMock(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "identity_providers"`).
		WillReturnRows(sqlmock.NewRows([]string{"identity_provider_id"}).AddRow(7))
	mock.ExpectQuery(`INSERT INTO "client_identity_providers"`).
		WillReturnRows(sqlmock.NewRows([]string{"client_identity_provider_id"}).AddRow(1))
	mock.ExpectCommit()
	return db, mock
}

// OAU-034: DCR ran only the dangerous-scheme check on redirect_uris, swallowed
// URI insert errors, and stored a reversible copy of every secret.
func TestRegister_RedirectURIsAndSecrets(t *testing.T) {
	ctx := context.Background()
	register := func(t *testing.T, uris []string, method string, uriErr error) (*Client, *OAuthClientRegistrationResponseDTO, string) {
		t.Helper()
		var created *Client
		svc := newOAuthRegisterSvc(registerTxDB(t),
			&mockClientRepo{createFn: func(c *Client) (*Client, error) { c.ClientID = 10; created = c; return c, nil }},
			&mockClientURIRepo{createFn: func(u *ClientURI) (*ClientURI, error) { return u, uriErr }},
			&mockTenantRepo{},
			&mockAuthEventService{})
		res, oerr := svc.Register(ctx, OAuthClientRegistrationRequestDTO{
			ClientName: "App", RedirectURIs: uris, TokenEndpointAuthMethod: method,
		}, 1)
		if oerr != nil {
			return created, nil, oerr.Code
		}
		return created, res, ""
	}

	for _, uri := range []string{"http://app.example.com/cb", "https://app.example.com/cb#frag", "https://user:pw@app.example.com/cb", "myapp:/cb"} {
		_, _, code := register(t, []string{uri}, "client_secret_basic", nil)
		assert.Equal(t, "invalid_redirect_uri", code, uri)
	}

	_, _, code := register(t, []string{"https://app.example.com/cb"}, "client_secret_basic", errors.New("insert failed"))
	assert.Equal(t, "server_error", code, "a failing URI insert fails the registration")

	created, _, code := register(t, []string{"https://app.example.com/cb"}, "client_secret_basic", nil)
	require.Empty(t, code)
	assert.Nil(t, created.SecretEncrypted, "only client_secret_jwt needs a reversible secret")
	assert.NotNil(t, created.SecretHash)
}

// RFC 7591 asks for a redirect URI only where a flow sends the browser back.
// An app that signs in as itself registers as machine-to-machine, with no
// sign-in method attached: nobody signs in to it.
func TestRegister_MachineToMachine(t *testing.T) {
	db, mock := newMockDB(t)
	mock.ExpectBegin()
	mock.ExpectCommit()
	var created *Client
	svc := newOAuthRegisterSvc(db,
		&mockClientRepo{createFn: func(c *Client) (*Client, error) { c.ClientID = 10; created = c; return c, nil }},
		&mockClientURIRepo{}, &mockTenantRepo{}, &mockAuthEventService{})

	res, oerr := svc.Register(context.Background(), OAuthClientRegistrationRequestDTO{
		ClientName: "Nightly job", GrantTypes: []string{GrantTypeClientCredentials}, Scope: "orders:read",
	}, 1)

	require.Nil(t, oerr)
	assert.Equal(t, shared.ClientTypeM2M, created.ClientType)
	assert.Nil(t, created.Domain)
	assert.NotEmpty(t, res.ClientSecret)
	assert.Empty(t, res.RedirectURIs)
	assert.Equal(t, "orders:read", res.Scope, "RFC 7591 §3.2.1: what was registered is returned")
	assert.Empty(t, res.ResponseTypes)
	require.NoError(t, mock.ExpectationsWereMet())
}
