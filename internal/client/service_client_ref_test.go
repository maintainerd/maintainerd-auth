package client

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRefClientService(clientRepo ClientRepository, uriRepo ClientURIRepository) ClientService {
	return newTestClientService(nil, clientRepo, uriRepo, &mockIdentityProviderReader{},
		&mockPermissionReader{}, &mockClientPermissionRepo{}, &mockClientAPIRepo{}, &mockClientRoleRepo{}, &mockRoleReader{}, &mockAPIReader{}, &mockActorReader{}, nil, nil)
}

func TestClientService_SystemIdentityClient(t *testing.T) {
	id := "identity-client"
	t.Run("found", func(t *testing.T) {
		var got []any
		svc := newRefClientService(&mockClientRepo{findActiveSystemByTenantIDNameFn: func(tenantID int64, name string) (*Client, error) {
			got = []any{tenantID, name}
			return &Client{ClientID: 5, TenantID: 7, Identifier: &id, Status: shared.StatusActive}, nil
		}}, &mockClientURIRepo{})
		ref, err := svc.SystemIdentityClient(context.Background(), 7)
		require.NoError(t, err)
		assert.Equal(t, &shared.ClientRef{ClientID: 5, TenantID: 7, Identifier: id, Status: shared.StatusActive}, ref)
		assert.Equal(t, []any{int64(7), shared.SystemClientNameAuthIdentity}, got)
	})
	t.Run("miss", func(t *testing.T) {
		ref, err := newRefClientService(&mockClientRepo{}, &mockClientURIRepo{}).SystemIdentityClient(context.Background(), 7)
		require.NoError(t, err)
		assert.Nil(t, ref)
	})
	t.Run("read error", func(t *testing.T) {
		svc := newRefClientService(&mockClientRepo{findActiveSystemByTenantIDNameFn: func(int64, string) (*Client, error) {
			return nil, assert.AnError
		}}, &mockClientURIRepo{})
		_, err := svc.SystemIdentityClient(context.Background(), 7)
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestClientService_ClientRef(t *testing.T) {
	t.Run("no identifier", func(t *testing.T) {
		svc := newRefClientService(&mockClientRepo{findByIDFn: func(id any) (*Client, error) {
			assert.Equal(t, int64(9), id)
			return &Client{ClientID: 9, TenantID: 7, Status: shared.StatusActive}, nil
		}}, &mockClientURIRepo{})
		ref, err := svc.ClientRef(context.Background(), 9)
		require.NoError(t, err)
		assert.Equal(t, &shared.ClientRef{ClientID: 9, TenantID: 7, Status: shared.StatusActive}, ref)
	})
	t.Run("miss", func(t *testing.T) {
		ref, err := newRefClientService(&mockClientRepo{}, &mockClientURIRepo{}).ClientRef(context.Background(), 9)
		require.NoError(t, err)
		assert.Nil(t, ref)
	})
	t.Run("read error", func(t *testing.T) {
		svc := newRefClientService(&mockClientRepo{findByIDFn: func(any) (*Client, error) { return nil, assert.AnError }}, &mockClientURIRepo{})
		_, err := svc.ClientRef(context.Background(), 9)
		require.ErrorIs(t, err, assert.AnError)
	})
}

// The candidate is matched against the client's redirect URIs in the tenant,
// with the exact-match rule of MatchClientRedirectURI.
func TestClientService_MatchRedirectURI(t *testing.T) {
	const cb = "https://app.example.com/cb"
	uris := func(got *[]any, rows []ClientURI, err error) *mockClientURIRepo {
		return &mockClientURIRepo{findByClientIDAndTypeFn: func(clientID int64, uriType string, tenantID int64) ([]ClientURI, error) {
			*got = []any{clientID, uriType, tenantID}
			return rows, err
		}}
	}
	t.Run("match", func(t *testing.T) {
		var got []any
		svc := newRefClientService(&mockClientRepo{}, uris(&got, []ClientURI{{URI: cb, Type: shared.ClientURITypeRedirect}}, nil))
		mismatch, err := svc.MatchRedirectURI(context.Background(), 7, 9, cb)
		require.NoError(t, err)
		require.NoError(t, mismatch)
		assert.Equal(t, []any{int64(9), shared.ClientURITypeRedirect, int64(7)}, got)
	})
	t.Run("no match", func(t *testing.T) {
		var got []any
		svc := newRefClientService(&mockClientRepo{}, uris(&got, []ClientURI{{URI: "https://other.example/cb", Type: shared.ClientURITypeRedirect}}, nil))
		mismatch, err := svc.MatchRedirectURI(context.Background(), 7, 9, cb)
		require.NoError(t, err)
		require.ErrorContains(t, mismatch, "does not match")
	})
	t.Run("none registered", func(t *testing.T) {
		var got []any
		svc := newRefClientService(&mockClientRepo{}, uris(&got, nil, nil))
		mismatch, err := svc.MatchRedirectURI(context.Background(), 7, 9, cb)
		require.NoError(t, err)
		require.ErrorContains(t, mismatch, "no redirect URIs registered")
	})
	t.Run("read error", func(t *testing.T) {
		var got []any
		svc := newRefClientService(&mockClientRepo{}, uris(&got, nil, assert.AnError))
		mismatch, err := svc.MatchRedirectURI(context.Background(), 7, 9, cb)
		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mismatch)
	})
}

// The lookup is the tenant's active system client by name, soft-delete scoped
// and without preloads.
func TestClientRepository_FindActiveSystemByTenantIDAndName(t *testing.T) {
	const q = `SELECT \* FROM "clients" WHERE \(is_system = \$1 AND status = \$2 AND name = \$3\) AND tenant_id = \$4 AND "clients"."deleted_at" IS NULL ORDER BY "clients"."client_id" LIMIT \$5$`
	t.Run("found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WithArgs(true, shared.StatusActive, "auth-identity", int64(7), 1).
			WillReturnRows(sqlmock.NewRows([]string{"client_id", "tenant_id"}).AddRow(int64(5), int64(7)))
		c, err := NewClientRepository(db).FindActiveSystemByTenantIDAndName(context.Background(), 7, "auth-identity")
		require.NoError(t, err)
		require.NotNil(t, c)
		assert.Equal(t, int64(5), c.ClientID)
		require.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("miss", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows([]string{"client_id"}))
		c, err := NewClientRepository(db).FindActiveSystemByTenantIDAndName(context.Background(), 7, "auth-identity")
		require.NoError(t, err)
		assert.Nil(t, c)
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WillReturnError(errors.New("db down"))
		_, err := NewClientRepository(db).FindActiveSystemByTenantIDAndName(context.Background(), 7, "auth-identity")
		require.Error(t, err)
	})
}
