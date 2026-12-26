package user

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/maintainerd/maintainerd-auth/internal/platform/ptr"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// IAM-003: the escalation guard compares permission rows, so the query returns
// each row's id with its name.
func TestUserRepository_EffectivePermissions(t *testing.T) {
	db, mock := newMockGormDB(t)
	repo := NewUserRepository(db)
	mock.ExpectQuery(`SELECT permissions\.permission_id AS id,permissions\.name AS name FROM "user_roles".* UNION .*permissions\.is_system = FALSE`).
		WithArgs(int64(42), shared.StatusActive, shared.StatusActive, int64(1),
			int64(42), shared.StatusActive, shared.StatusActive, shared.RoleSuperAdmin, int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(7, "reports:read").AddRow(9, "reports:read"))

	held, err := repo.EffectivePermissions(context.Background(), 42, 1)
	require.NoError(t, err)
	assert.Equal(t, []shared.PermissionRef{{ID: 7, Name: "reports:read"}, {ID: 9, Name: "reports:read"}}, held)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestNewUserRepository(t *testing.T) {
	db, _ := newMockGormDB(t)
	repo := NewUserRepository(db)
	require.NotNil(t, repo)
}

func TestUserRepository_FindByUsernameAndTenantID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"user_id", "user_uuid", "username", "email"}).
			AddRow(42, testUserUUID, "testuser", "test@test.com")
		// No ORDER BY: the unique index answers it; ORDER BY user_id LIMIT 1
		// planned as a walk of users_pkey over every user.
		mock.ExpectQuery(`SELECT \* FROM "users" WHERE lower\(username\) = lower\(\$1\) AND tenant_id = \$2 AND "users"\."deleted_at" IS NULL LIMIT \$3$`).
			WithArgs("testuser", int64(1), 1).
			WillReturnRows(rows)

		result, err := repo.FindByUsernameAndTenantID(context.Background(), "testuser", 1)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "testuser", result.Username)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindByUsernameAndTenantID(context.Background(), "missing", 1)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindByUsernameAndTenantID(context.Background(), "testuser", 1)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_FindByEmailAndTenantID_AdditionalCases(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"user_id", "user_uuid", "email"}).
			AddRow(42, testUserUUID, "test@test.com")
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WithArgs("test@test.com", int64(1), 1).
			WillReturnRows(rows)

		result, err := repo.FindByEmailAndTenantID(context.Background(), "test@test.com", 1)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "test@test.com", result.Email)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindByEmailAndTenantID(context.Background(), "missing@test.com", 1)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindByEmailAndTenantID(context.Background(), "test@test.com", 1)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// AUN-005: the lookup is case-insensitive, matching the lower(email) unique index.
func TestUserRepository_FindByEmailAndTenantID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"user_id", "user_uuid", "email"}).
			AddRow(42, testUserUUID, "test@test.com")
		mock.ExpectQuery(`SELECT \* FROM "users" WHERE lower\(email\) = lower\(\$1\) AND tenant_id = \$2 AND "users"\."deleted_at" IS NULL LIMIT \$3$`).
			WithArgs("test@test.com", int64(1), 1).
			WillReturnRows(rows)

		result, err := repo.FindByEmailAndTenantID(context.Background(), "test@test.com", 1)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "test@test.com", result.Email)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindByEmailAndTenantID(context.Background(), "missing@test.com", 1)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindByEmailAndTenantID(context.Background(), "test@test.com", 1)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_FindByPhoneAndTenantID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"user_id", "user_uuid", "phone"}).
			AddRow(42, testUserUUID, "1234567890")
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WithArgs("1234567890", int64(1), 1).
			WillReturnRows(rows)

		result, err := repo.FindByPhoneAndTenantID(context.Background(), "1234567890", 1)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "1234567890", result.Phone)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindByPhoneAndTenantID(context.Background(), "000", 1)
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindByPhoneAndTenantID(context.Background(), "1234567890", 1)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_FindSuperAdmin(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"user_id", "user_uuid", "username", "email"}).
			AddRow(1, testUserUUID, "admin", "admin@test.com")
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(rows)

		result, err := repo.FindSuperAdmin(context.Background())
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "admin", result.Username)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindSuperAdmin(context.Background())
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindSuperAdmin(context.Background())
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_FindRoles(t *testing.T) {
	t.Run("success with results", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"role_id", "role_uuid", "name"}).
			AddRow(10, testResourceUUID, shared.RoleRegistered)
		mock.ExpectQuery(`SELECT roles\.\* FROM "roles" JOIN user_roles ur ON ur.role_id = roles.role_id WHERE ur.user_id = \$1`).
			WithArgs(int64(42)).
			WillReturnRows(rows)

		result, err := repo.FindRoles(context.Background(), 42)
		require.NoError(t, err)
		assert.Len(t, result, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("empty results", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "roles"`).
			WillReturnRows(sqlmock.NewRows([]string{"role_id"}))

		result, err := repo.FindRoles(context.Background(), 99)
		require.NoError(t, err)
		assert.Len(t, result, 0)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "roles"`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindRoles(context.Background(), 42)
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_FindRolesPaginated(t *testing.T) {
	t.Run("success with results", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count\(.+\) FROM "roles"`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "roles" WHERE roles.role_id IN .+ LIMIT \$[0-9]+`).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_uuid", "name"}).
				AddRow(10, testResourceUUID, shared.RoleRegistered).
				AddRow(20, testUserUUID, "admin"))
		mock.ExpectQuery(`SELECT .+ FROM "role_permissions"`).
			WillReturnRows(sqlmock.NewRows([]string{"role_permission_id", "role_id", "permission_id"}))

		result, err := repo.FindRolesPaginated(context.Background(), GetUserRolesFilter{
			UserID: 42, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.Equal(t, int64(2), result.Total)
		assert.Len(t, result.Data, 2)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("empty results", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count\(.+\) FROM "roles"`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`SELECT .+ FROM "roles"`).
			WillReturnRows(sqlmock.NewRows([]string{"role_id"}))

		result, err := repo.FindRolesPaginated(context.Background(), GetUserRolesFilter{
			UserID: 42, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.Equal(t, int64(0), result.Total)
		assert.Len(t, result.Data, 0)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("count error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count\(.+\) FROM "roles"`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindRolesPaginated(context.Background(), GetUserRolesFilter{
			UserID: 42, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("deleted listing is scoped by users.tenant_id, not by identities (IDP-036)", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		tid := int64(7)

		// deleteUser hard-deletes a user's identities, so the semi-join through
		// user_identities can never match a deleted user.
		mock.ExpectQuery(`SELECT count.+FROM "users" WHERE users.tenant_id = \$1 AND users.deleted_at IS NOT NULL`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE users.tenant_id = \$1 AND users.deleted_at IS NOT NULL`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).
				AddRow(1, testResourceUUID, "user1"))
		expectProfilePreloads(mock, int64(1))

		result, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			TenantID: &tid, Deleted: true, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.Len(t, result.Data, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with status filter", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		active := "active"

		mock.ExpectQuery(`SELECT count\(.+\) FROM "roles"`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT .+ FROM "roles"`).
			WillReturnRows(sqlmock.NewRows([]string{"role_id", "role_uuid", "name"}).
				AddRow(10, testResourceUUID, shared.RoleRegistered))
		mock.ExpectQuery(`SELECT .+ FROM "role_permissions"`).
			WillReturnRows(sqlmock.NewRows([]string{"role_permission_id", "role_id", "permission_id"}))

		result, err := repo.FindRolesPaginated(context.Background(), GetUserRolesFilter{
			UserID: 42, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
			Status: &active,
		})
		require.NoError(t, err)
		assert.Equal(t, int64(1), result.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_FindBySubAndClientID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.MatchExpectationsInOrder(false)
		repo := NewUserRepository(db)

		rows := sqlmock.NewRows([]string{"user_id", "user_uuid", "username", "email"}).
			AddRow(42, testUserUUID, "testuser", "test@test.com")
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(rows)
		for i := 0; i < 20; i++ {
			mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"id"}))
		}

		result, err := repo.FindBySubAndClientID(context.Background(), "sub-1", "client-1")
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "testuser", result.Username)
	})

	t.Run("not found", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindBySubAndClientID(context.Background(), "unknown-sub", "unknown-client")
		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("db error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnError(errors.New("db error"))

		_, err := repo.FindBySubAndClientID(context.Background(), "sub-1", "client-1")
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// identityJoinRE matches identityInTenant as rendered (DAT-026).
var identityJoinRE = regexp.MustCompile(`\s+`).ReplaceAllString(regexp.QuoteMeta(identityInTenant), `\s+`)

func TestUserRepository_FindPaginated(t *testing.T) {
	t.Run("success with results", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "users".*ORDER BY users.created_at DESC, users.user_id DESC LIMIT \$[0-9]+`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).
				AddRow(1, testResourceUUID, "user1").
				AddRow(2, testUserUUID, "user2"))
		expectProfilePreloads(mock, int64(1), int64(2))

		result, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.Len(t, result.Data, 2)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("empty results", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "users".*ORDER BY users.created_at DESC, users.user_id DESC LIMIT \$[0-9]+`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with tenant filter", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		tid := int64(1)

		// One row per user, and a count Postgres accepts (not COUNT(DISTINCT("users"."*"))).
		// users.tenant_id, the identity probed per user (LATERAL ... LIMIT 1)
		// and the count in the tenant's index order keep both plans inside the
		// tenant (DAT-026).
		mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "users" `+identityJoinRE+` WHERE users\.tenant_id = \$1 AND "users"\."deleted_at" IS NULL ORDER BY users\.created_at DESC, users\.user_id DESC LIMIT \$2\) AS capped$`).
			WithArgs(tid, database.CountCap+1).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).
				AddRow(1, testResourceUUID, "user1"))
		expectProfilePreloads(mock, int64(1))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			TenantID: &tid, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// A text filter reaches its matches through their own indexes, so its
	// capped count stays unordered; the tenant identity is still probed per user.
	t.Run("with tenant filter and search", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		tid := int64(1)
		search := "ann"

		mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "users" ` + identityJoinRE + ` WHERE users\.tenant_id = \$1 AND \(users\.user_id = ANY \(ARRAY\(.+\)\)\) AND "users"\."deleted_at" IS NULL LIMIT \$8\) AS capped$`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`SELECT .+ FROM "users" ` + identityJoinRE + ` WHERE .+ ORDER BY users\.created_at DESC, users\.user_id DESC LIMIT \$8$`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{TenantID: &tid, Search: &search, Page: 1, Limit: 10})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// UIX-021: deleted=true lists only soft-deleted users, so the soft-delete
	// scope (deleted_at IS NULL) must not be applied as well.
	t.Run("deleted users only", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "users" WHERE users\.deleted_at IS NOT NULL LIMIT \$1\) AS capped$`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "users" WHERE users\.deleted_at IS NOT NULL ORDER BY`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).AddRow(1, testResourceUUID, "gone"))
		expectProfilePreloads(mock, int64(1))

		result, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			Deleted: true, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.Len(t, result.Data, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count`).WillReturnError(errors.New("db error"))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with client filter", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		cid := int64(5)

		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).
				AddRow(1, testResourceUUID, "user1"))
		expectProfilePreloads(mock, int64(1))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			ClientID: &cid, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with status filter", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE users.status IN \(\$1\) AND "users"\."deleted_at" IS NULL ORDER BY users.created_at DESC, users.user_id DESC LIMIT \$[0-9]+`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).
				AddRow(1, testResourceUUID, "user1"))
		expectProfilePreloads(mock, int64(1))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			Status: []string{"active"}, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("with role filter", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		rid := int64(10)

		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery(`SELECT .+ FROM "users"`).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username"}).
				AddRow(1, testResourceUUID, "user1"))
		expectProfilePreloads(mock, int64(1))

		_, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			RoleID: &rid, Page: 1, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// IDP-023: keyset pagination ignored `page` (no caller sent a cursor), so
	// page 2 returned page 1 again and total was always 0.
	t.Run("page 2 is offset and totals are reported", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)

		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(25))
		mock.ExpectQuery(`SELECT .+ FROM "users".*ORDER BY users.created_at DESC, users.user_id DESC LIMIT \$1 OFFSET \$2`).
			WithArgs(11, 10).
			WillReturnRows(sqlmock.NewRows([]string{"user_id"}))

		result, err := repo.FindPaginated(context.Background(), UserRepositoryGetFilter{
			Page: 2, Limit: 10, SortBy: "created_at", SortOrder: SortOrderDesc,
		})
		require.NoError(t, err)
		assert.Equal(t, int64(25), result.Total)
		assert.Equal(t, 2, result.Page)
		assert.Equal(t, 3, result.TotalPages)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_SetEmailVerified(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		userUUID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "users" SET "email_verified_at"=\$1,"is_email_verified"=\$2,"phone"=CASE WHEN is_phone_verified THEN phone END,"updated_at"=\$3 WHERE user_uuid = \$4 AND "users"\."deleted_at" IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := repo.SetEmailVerified(context.Background(), userUUID, true)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func expectProfilePreloads(mock sqlmock.Sqlmock, userIDs ...int64) {
	if len(userIDs) == 0 {
		return
	}
	args := make([]driver.Value, len(userIDs)+1)
	for i, uid := range userIDs {
		args[i] = uid
	}
	args[len(userIDs)] = true
	rows := sqlmock.NewRows([]string{"profile_id", "user_id", "is_default", "display_name"})
	for i, uid := range userIDs {
		rows.AddRow(i+1, uid, true, fmt.Sprintf("Test User %d", i+1))
	}
	mock.ExpectQuery(`SELECT \* FROM "profiles" WHERE`).
		WithArgs(args...).
		WillReturnRows(rows)
}

func TestUserRepository_SetStatus(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		userUUID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "users" SET "status"=\$1,"updated_at"=\$2 WHERE user_uuid = \$3 AND "users"\."deleted_at" IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := repo.SetStatus(context.Background(), userUUID, shared.StatusActive)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_SetForcePasswordChange(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		userUUID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "users" SET "force_password_change"=\$1,"updated_at"=\$2 WHERE user_uuid = \$3 AND "users"\."deleted_at" IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := repo.SetForcePasswordChange(context.Background(), userUUID, true)
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_UpdateEmail(t *testing.T) {
	// UPDATED: the statement used to set the email column alone, which left
	// is_email_verified / email_verified_at describing the OLD address. The only
	// caller is the OTP-confirmed email change, where the user has just proved
	// control of the new mailbox — so the verification state must move with it,
	// in the same statement. Without that an unverified user stayed blocked by
	// enforceLoginEmailVerification despite having just verified.
	t.Run("advances verification state atomically with the address", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		userUUID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "users" SET "email"=\$1,"email_verified_at"=\$2,"is_email_verified"=\$3,"username"=CASE WHEN lower\(username\) = lower\(email\) THEN \$4 ELSE username END,"updated_at"=\$5 WHERE user_uuid = \$6 AND "users"\."deleted_at" IS NULL`).
			WithArgs("new@test.com", sqlmock.AnyArg(), true, "new@test.com", sqlmock.AnyArg(), userUUID).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := repo.UpdateEmail(context.Background(), userUUID, "new@test.com")
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_UpdateUsername(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		repo := NewUserRepository(db)
		userUUID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "users" SET "username"=\$1,"updated_at"=\$2 WHERE user_uuid = \$3 AND "users"\."deleted_at" IS NULL`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := repo.UpdateUsername(context.Background(), userUUID, "newuser")
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_CountByStatus(t *testing.T) {
	const q = `SELECT COUNT\(DISTINCT\("users"."user_id"\)\) FROM "users" JOIN user_identities ON users.user_id = user_identities.user_id WHERE `
	t.Run("all live users with an identity in the tenant", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q + `user_identities.tenant_id = \$1 AND "users"."deleted_at" IS NULL$`).
			WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
		n, err := NewUserRepository(db).CountByStatus(context.Background(), 9, "")
		require.NoError(t, err)
		assert.Equal(t, int64(4), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("one status", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q+`users.status = \$1 AND user_identities.tenant_id = \$2 AND "users"."deleted_at" IS NULL$`).
			WithArgs("suspended", int64(9)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		n, err := NewUserRepository(db).CountByStatus(context.Background(), 9, "suspended")
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT COUNT`).WillReturnError(errors.New("db down"))
		_, err := NewUserRepository(db).CountByStatus(context.Background(), 9, "")
		require.Error(t, err)
	})
}

// DAT-024: the search is one single-column SELECT per column, UNIONed, so each
// branch can use its own partial trigram index.
func TestMatchedUserIDs(t *testing.T) {
	search := matchedUserIDs(false, true)
	assert.Equal(t, 6, strings.Count(search, "LIKE ?"))
	assert.Equal(t, 5, strings.Count(search, " UNION "))
	assert.NotContains(t, search, " OR ", "an OR defeats the partial trigram indexes")
	assert.Contains(t, search, "FROM users WHERE deleted_at IS NULL AND lower(phone) LIKE ?", "phone matches lower(), as its index does")
	assert.Contains(t, search, "FROM profiles WHERE is_default AND deleted_at IS NULL AND lower(display_name)")

	names := matchedUserIDs(false, false)
	assert.Equal(t, 3, strings.Count(names, "LIKE ?"))
	assert.NotContains(t, names, "FROM users")

	deleted := matchedUserIDs(true, true)
	assert.Contains(t, deleted, "FROM users WHERE deleted_at IS NOT NULL AND lower(username)")
	assert.Contains(t, deleted, "FROM profiles WHERE is_default AND deleted_at IS NULL", "a profile is never soft-deleted for a listed user")
}

func TestUserCursor_RoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 18, 23, 59, 1, 123456000, time.UTC)
	gotAt, gotID, err := decodeUserCursor(encodeUserCursor(at, 42))
	require.NoError(t, err)
	assert.True(t, at.Equal(gotAt))
	assert.EqualValues(t, 42, gotID)

	for _, bad := range []string{"%%%", "", "bm90LWEtY3Vyc29y", "MTIzLmFiYw"} {
		_, _, err := decodeUserCursor(bad)
		require.Error(t, err, bad)
		assert.Contains(t, err.Error(), "invalid cursor")
	}
}

func TestUserRepository_FindPaginated_Keyset(t *testing.T) {
	cols := []string{"user_id", "user_uuid", "username", "created_at"}
	at := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)

	t.Run("a full page with one extra row hands back a cursor", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10001))
		mock.ExpectQuery(`SELECT .+ FROM "users".*ORDER BY users.created_at DESC, users.user_id DESC LIMIT \$1`).
			WithArgs(3).
			WillReturnRows(sqlmock.NewRows(cols).AddRow(3, testResourceUUID, "c", at).AddRow(2, testUserUUID, "b", at).AddRow(1, testUserUUID, "a", at))
		expectProfilePreloads(mock, int64(3), int64(2), int64(1))

		res, err := NewUserRepository(db).FindPaginated(context.Background(), UserRepositoryGetFilter{Page: 1, Limit: 2})
		require.NoError(t, err)
		assert.Len(t, res.Data, 2)
		assert.True(t, res.TotalIsEstimate)
		assert.EqualValues(t, 10000, res.Total)
		assert.Equal(t, encodeUserCursor(at, 2), res.Cursor)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a cursor continues after its row and replaces the offset", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
		mock.ExpectQuery(`SELECT .+ FROM "users" WHERE \(users.created_at, users.user_id\) < \(\$1, \$2\) AND .+LIMIT \$3$`).
			WithArgs(at, int64(7), 3).
			WillReturnRows(sqlmock.NewRows(cols))

		res, err := NewUserRepository(db).FindPaginated(context.Background(), UserRepositoryGetFilter{
			Page: 9, Limit: 2, Cursor: encodeUserCursor(at, 7), SortBy: "created_at", SortOrder: "desc",
		})
		require.NoError(t, err)
		assert.Empty(t, res.Cursor)
		assert.False(t, res.TotalIsEstimate)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a cursor with another sort order is refused", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
		_, err := NewUserRepository(db).FindPaginated(context.Background(), UserRepositoryGetFilter{
			Limit: 2, Cursor: encodeUserCursor(at, 7), SortBy: "username", SortOrder: "asc",
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cursor cannot be combined")
	})

	t.Run("an undecodable cursor is refused", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
		_, err := NewUserRepository(db).FindPaginated(context.Background(), UserRepositoryGetFilter{Limit: 2, Cursor: "nope"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid cursor")
	})

	t.Run("another sort never offers a cursor, and a skipped total stays omitted", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT .+ FROM "users".*ORDER BY users.username ASC, users.user_id DESC LIMIT \$1`).
			WillReturnRows(sqlmock.NewRows(cols).AddRow(1, testResourceUUID, "a", at).AddRow(2, testUserUUID, "b", at))
		expectProfilePreloads(mock, int64(1), int64(2))

		res, err := NewUserRepository(db).FindPaginated(pagination.WithoutTotal(context.Background()), UserRepositoryGetFilter{Limit: 1, SortBy: "username", SortOrder: "asc"})
		require.NoError(t, err)
		assert.Empty(t, res.Cursor)
		assert.EqualValues(t, pagination.TotalOmitted, res.Total)
		assert.Equal(t, pagination.TotalOmitted, res.TotalPages)
	})

	t.Run("search and full-name filters become the UNION conditions", func(t *testing.T) {
		for _, f := range []UserRepositoryGetFilter{
			{Search: ptr.Ptr("Ann"), Page: 1, Limit: 10},
			{Fullname: ptr.Ptr("Ann"), Page: 1, Limit: 10},
		} {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "users" WHERE \(users.user_id = ANY \(ARRAY\(SELECT user_id FROM .+ UNION .+\)\)`).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			mock.ExpectQuery(`SELECT .+ FROM "users" WHERE \(users.user_id = ANY`).WillReturnRows(sqlmock.NewRows(cols))
			_, err := NewUserRepository(db).FindPaginated(context.Background(), f)
			require.NoError(t, err)
			assert.NoError(t, mock.ExpectationsWereMet())
		}
	})
}
