package client

import (
	"context"
	"strings"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newMachineClientService(clientRepo ClientRepository, permRepo ClientPermissionRepository, roleRepo ClientRoleRepository) ClientService {
	return newTestClientService(nil, clientRepo, &mockClientURIRepo{}, &mockIdentityProviderReader{},
		&mockPermissionReader{}, permRepo, &mockClientAPIRepo{}, roleRepo, &mockRoleReader{}, &mockAPIReader{}, &mockActorReader{}, nil, nil)
}

func TestClientService_ResolvePermissions(t *testing.T) {
	t.Run("direct grants first, then inherited ones not already granted", func(t *testing.T) {
		var gotDirect, gotInherited []any
		svc := newMachineClientService(&mockClientRepo{},
			&mockClientPermissionRepo{findGrantedPermissionNamesFn: func(clientID int64, audience string) ([]string, error) {
				gotDirect = []any{clientID, audience}
				return []string{"api:read", "api:write"}, nil
			}},
			&mockClientRoleRepo{findInheritedPermissionNamesFn: func(clientID int64, audience string) ([]string, error) {
				gotInherited = []any{clientID, audience}
				return []string{"api:write", "api:admin", "api:admin"}, nil
			}})

		names, err := svc.ResolvePermissions(context.Background(), 3, "  https://api.example.com ")
		require.NoError(t, err)
		assert.Equal(t, []string{"api:read", "api:write", "api:admin"}, names)
		// The audience is trimmed once, before either query sees it.
		assert.Equal(t, []any{int64(3), "https://api.example.com"}, gotDirect)
		assert.Equal(t, []any{int64(3), "https://api.example.com"}, gotInherited)
	})

	t.Run("a failed direct read is returned", func(t *testing.T) {
		svc := newMachineClientService(&mockClientRepo{},
			&mockClientPermissionRepo{findGrantedPermissionNamesFn: func(int64, string) ([]string, error) { return nil, assert.AnError }},
			&mockClientRoleRepo{findInheritedPermissionNamesFn: func(int64, string) ([]string, error) {
				t.Fatal("inherited permissions read after a failed direct read")
				return nil, nil
			}})
		names, err := svc.ResolvePermissions(context.Background(), 3, "")
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, names)
	})

	t.Run("a failed inherited read is returned", func(t *testing.T) {
		svc := newMachineClientService(&mockClientRepo{},
			&mockClientPermissionRepo{findGrantedPermissionNamesFn: func(int64, string) ([]string, error) { return []string{"api:read"}, nil }},
			&mockClientRoleRepo{findInheritedPermissionNamesFn: func(int64, string) ([]string, error) { return nil, assert.AnError }})
		names, err := svc.ResolvePermissions(context.Background(), 3, "")
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, names)
	})
}

// newRecordingGormDB is a mock db that records each statement it runs.
func newRecordingGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, *[]string) {
	t.Helper()
	var executed []string
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(
		func(_, actualSQL string) error {
			executed = append(executed, actualSQL)
			return nil
		})))
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return db, mock, &executed
}

// client_roles and client_permissions carry no deleted_at or status of their
// own, so the queries that join through them must filter the roles,
// permissions and APIs they reach. Otherwise deactivating or soft-deleting a
// role or a permission revokes nothing: the grant keeps landing in every
// token the client mints.
func TestClientPermissionRepository_FindGrantedPermissionNames(t *testing.T) {
	t.Run("audience scoped, deleted and inactive rows filtered", func(t *testing.T) {
		db, mock, executed := newRecordingGormDB(t)
		mock.ExpectQuery("").
			WithArgs(int64(3), shared.StatusActive, "https://secret.maintainerd.local", shared.StatusActive).
			WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("api:read").AddRow("api:write"))

		names, err := NewClientPermissionRepository(db).FindGrantedPermissionNames(context.Background(), 3, "https://secret.maintainerd.local")
		require.NoError(t, err)
		assert.Equal(t, []string{"api:read", "api:write"}, names)
		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, *executed, 1)
		q := (*executed)[0]
		for _, want := range []string{`SELECT DISTINCT p.name FROM "client_permissions"`, "JOIN client_apis", "JOIN apis", "a.identifier =", "a.status =", "a.deleted_at IS NULL", "p.deleted_at IS NULL", "p.status ="} {
			assert.Contains(t, q, want)
		}
	})

	t.Run("no audience reads every API", func(t *testing.T) {
		db, mock, executed := newRecordingGormDB(t)
		mock.ExpectQuery("").WithArgs(int64(3), shared.StatusActive).
			WillReturnRows(sqlmock.NewRows([]string{"name"}))
		names, err := NewClientPermissionRepository(db).FindGrantedPermissionNames(context.Background(), 3, "")
		require.NoError(t, err)
		assert.Empty(t, names)
		assert.False(t, strings.Contains((*executed)[0], "JOIN apis"))
	})

	t.Run("a query error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT p.name`).WillReturnError(assert.AnError)
		names, err := NewClientPermissionRepository(db).FindGrantedPermissionNames(context.Background(), 3, "")
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, names)
	})
}

func TestClientRoleRepository_FindInheritedPermissionNames(t *testing.T) {
	t.Run("audience scoped, deleted and inactive rows filtered", func(t *testing.T) {
		db, mock, executed := newRecordingGormDB(t)
		mock.ExpectQuery("").
			WithArgs(int64(3), shared.StatusActive, shared.StatusActive, "https://secret.maintainerd.local", shared.StatusActive).
			WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("api:write"))

		names, err := NewClientRoleRepository(db).FindInheritedPermissionNames(context.Background(), 3, "https://secret.maintainerd.local")
		require.NoError(t, err)
		assert.Equal(t, []string{"api:write"}, names)
		require.NoError(t, mock.ExpectationsWereMet())
		require.Len(t, *executed, 1)
		q := (*executed)[0]
		// The roles join is the load-bearing part: role_id is already on
		// client_roles, so without joining roles there is nothing to filter on.
		for _, want := range []string{`SELECT DISTINCT p.name FROM "client_roles"`, "JOIN roles", "JOIN role_permissions", "JOIN apis", "a.identifier =", "a.status =", "r.deleted_at IS NULL", "r.status =", "p.deleted_at IS NULL", "p.status ="} {
			assert.Contains(t, q, want)
		}
	})

	t.Run("no audience reads every API", func(t *testing.T) {
		db, mock, executed := newRecordingGormDB(t)
		mock.ExpectQuery("").WithArgs(int64(3), shared.StatusActive, shared.StatusActive).
			WillReturnRows(sqlmock.NewRows([]string{"name"}))
		names, err := NewClientRoleRepository(db).FindInheritedPermissionNames(context.Background(), 3, "")
		require.NoError(t, err)
		assert.Empty(t, names)
		assert.False(t, strings.Contains((*executed)[0], "JOIN apis"))
	})

	t.Run("a query error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT p.name`).WillReturnError(assert.AnError)
		names, err := NewClientRoleRepository(db).FindInheritedPermissionNames(context.Background(), 3, "")
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, names)
	})
}
