package client

import (
	"context"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientService_IsClientAudience(t *testing.T) {
	build := func(caRepo *mockClientAPIRepo) ClientService {
		return buildFullClientService(t, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, caRepo, &mockAPIRepo{}, &mockUserRepo{}, &mockTenantRepo{}, nil)
	}

	t.Run("a linked active API is an audience", func(t *testing.T) {
		var got []any
		svc := build(&mockClientAPIRepo{countAudienceFn: func(tenantID, clientID int64, identifier string) (int64, error) {
			got = []any{tenantID, clientID, identifier}
			return 1, nil
		}})
		ok, err := svc.IsClientAudience(context.Background(), 1, 10, "https://api.example.com")
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, []any{int64(1), int64(10), "https://api.example.com"}, got)
	})

	t.Run("no link is not an audience", func(t *testing.T) {
		svc := build(&mockClientAPIRepo{})
		ok, err := svc.IsClientAudience(context.Background(), 1, 10, "https://api.example.com")
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("a query error is returned, never a pass", func(t *testing.T) {
		svc := build(&mockClientAPIRepo{countAudienceFn: func(int64, int64, string) (int64, error) { return 1, assert.AnError }})
		ok, err := svc.IsClientAudience(context.Background(), 1, 10, "https://api.example.com")
		require.ErrorIs(t, err, assert.AnError)
		assert.False(t, ok)
	})
}

func TestClientService_APIDisplayName(t *testing.T) {
	build := func(caRepo *mockClientAPIRepo) ClientService {
		return buildFullClientService(t, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, caRepo, &mockAPIRepo{}, &mockUserRepo{}, &mockTenantRepo{}, nil)
	}
	find := func(api *API, err error) *mockClientAPIRepo {
		return &mockClientAPIRepo{findAPIByIdentifierFn: func(int64, string) (*API, error) { return api, err }}
	}

	for name, tc := range map[string]struct {
		repo *mockClientAPIRepo
		want string
		err  error
	}{
		"the display name wins":           {repo: find(&API{APIID: 1, Name: "orders", DisplayName: "Orders API"}, nil), want: "Orders API"},
		"the name when no display name":   {repo: find(&API{APIID: 1, Name: "orders"}, nil), want: "orders"},
		"empty when there is no such API": {repo: find(nil, nil), want: ""},
		"the lookup error":                {repo: find(nil, assert.AnError), err: assert.AnError},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := build(tc.repo).APIDisplayName(context.Background(), 1, "https://api.example.com")
			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestClientAPIRepository_CountAudience(t *testing.T) {
	t.Run("counts the client's links to an active API of the tenant", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "apis" JOIN client_apis ON client_apis\.api_id = apis\.api_id WHERE apis\.identifier = \$1 AND apis\.status = \$2 AND apis\.deleted_at IS NULL AND client_apis\.client_id = \$3 AND apis\.tenant_id = \$4 AND "apis"\."deleted_at" IS NULL`).
			WithArgs("https://api.example.com", "active", int64(10), int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		n, err := NewClientAPIRepository(gdb).CountAudience(context.Background(), 1, 10, "https://api.example.com")
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "apis"`).WillReturnError(assert.AnError)
		_, err := NewClientAPIRepository(gdb).CountAudience(context.Background(), 1, 10, "x")
		require.Error(t, err)
	})
}

func TestClientAPIRepository_FindAPIByIdentifier(t *testing.T) {
	const query = `SELECT \* FROM "apis" WHERE identifier = \$1 AND tenant_id = \$2 AND "apis"\."deleted_at" IS NULL LIMIT \$3`

	t.Run("found", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(query).WithArgs("https://api.example.com", int64(1), 1).
			WillReturnRows(sqlmock.NewRows([]string{"api_id", "name", "display_name"}).AddRow(7, "orders", "Orders API"))
		api, err := NewClientAPIRepository(gdb).FindAPIByIdentifier(context.Background(), 1, "https://api.example.com")
		require.NoError(t, err)
		require.NotNil(t, api)
		assert.Equal(t, "Orders API", api.DisplayName)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("none is nil", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"api_id"}))
		api, err := NewClientAPIRepository(gdb).FindAPIByIdentifier(context.Background(), 1, "x")
		require.NoError(t, err)
		assert.Nil(t, api)
	})

	t.Run("error", func(t *testing.T) {
		gdb, mock := newMockGormDBRegex(t)
		mock.ExpectQuery(query).WillReturnError(assert.AnError)
		_, err := NewClientAPIRepository(gdb).FindAPIByIdentifier(context.Background(), 1, "x")
		require.Error(t, err)
	})
}

func TestClientService_IsServiceAPI(t *testing.T) {
	build := func(caRepo *mockClientAPIRepo) ClientService {
		return buildFullClientService(t, &mockClientRepo{}, &mockClientURIRepo{}, &mockIdentityProviderRepo{},
			&mockPermissionRepo{}, &mockClientPermissionRepo{}, caRepo, &mockAPIRepo{}, &mockUserRepo{}, &mockTenantRepo{}, nil)
	}
	count := func(n int64, err error) *mockClientAPIRepo {
		return &mockClientAPIRepo{countServiceAPIsFn: func(int64, int64, []string) (int64, error) { return n, err }}
	}
	ok, err := build(count(1, nil)).IsServiceAPI(context.Background(), 1, 42, []string{"https://api.example.com"})
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = build(count(0, nil)).IsServiceAPI(context.Background(), 1, 42, []string{"x"})
	require.NoError(t, err)
	assert.False(t, ok)
	ok, err = build(count(1, assert.AnError)).IsServiceAPI(context.Background(), 1, 42, []string{"x"})
	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, ok)
}

func TestClientAPIRepository_CountServiceAPIs(t *testing.T) {
	gdb, mock := newMockGormDBRegex(t)
	mock.ExpectQuery(`SELECT count\(\*\) FROM "apis" WHERE \(service_id = \$1 AND identifier IN \(\$2,\$3\)\) AND tenant_id = \$4 AND "apis"\."deleted_at" IS NULL`).
		WithArgs(int64(42), "a", "b", int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	n, err := NewClientAPIRepository(gdb).CountServiceAPIs(context.Background(), 1, 42, []string{"a", "b"})
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}
