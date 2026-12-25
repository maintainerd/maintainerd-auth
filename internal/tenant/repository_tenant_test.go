package tenant

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTenantRepository_FindByName(t *testing.T) {
	now := time.Now()

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE name = \$1 AND "tenants"."deleted_at" IS NULL ORDER BY "tenants"."tenant_id" LIMIT \$2`).
			WithArgs("acme", 1).
			WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "tenant_uuid", "name", "status", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), "acme", "active", now, now))

		result, err := NewTenantRepository(db).FindByName(context.Background(), "acme")

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, "acme", result.Name)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found returns nil", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE name = \$1 AND "tenants"."deleted_at" IS NULL ORDER BY "tenants"."tenant_id" LIMIT \$2`).
			WithArgs("missing", 1).
			WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "tenant_uuid", "name"}))

		result, err := NewTenantRepository(db).FindByName(context.Background(), "missing")

		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE name = \$1`).
			WithArgs("acme", 1).
			WillReturnError(assert.AnError)

		result, err := NewTenantRepository(db).FindByName(context.Background(), "acme")

		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestTenantRepository_FindSystem(t *testing.T) {
	now := time.Now()

	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE is_system = \$1 AND "tenants"."deleted_at" IS NULL ORDER BY "tenants"."tenant_id" LIMIT \$2`).
			WithArgs(true, 1).
			WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "tenant_uuid", "name", "is_system", "status", "created_at", "updated_at"}).
				AddRow(1, uuid.New(), "system", true, "active", now, now))

		result, err := NewTenantRepository(db).FindSystem(context.Background())

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.IsSystem)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found returns nil", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE is_system = \$1 AND "tenants"."deleted_at" IS NULL ORDER BY "tenants"."tenant_id" LIMIT \$2`).
			WithArgs(true, 1).
			WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "tenant_uuid", "name"}))

		result, err := NewTenantRepository(db).FindSystem(context.Background())

		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE is_system = \$1`).
			WithArgs(true, 1).
			WillReturnError(assert.AnError)

		result, err := NewTenantRepository(db).FindSystem(context.Background())

		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestTenantRepository_FindPaginated(t *testing.T) {
	db, mock := newMockGormDB(t)
	now := time.Now()
	name := "acme"
	system := false

	mock.ExpectQuery(`SELECT count\(\*\) FROM "tenants" WHERE.*name.*display_name.*description.*status IN.*is_system`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE.*name.*display_name.*description.*status IN.*is_system.*ORDER BY name ASC LIMIT`).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "tenant_uuid", "name", "display_name", "description", "status", "is_system", "created_at", "updated_at"}).
			AddRow(1, uuid.New(), "acme", "Acme", "desc", "active", false, now, now))

	result, err := NewTenantRepository(db).FindPaginated(context.Background(), TenantRepositoryGetFilter{
		Name:        &name,
		DisplayName: &name,
		Description: &name,
		Status:      []string{"active"},
		IsSystem:    &system,
		Page:        1,
		Limit:       10,
		SortBy:      "name",
		SortOrder:   "asc",
	})

	require.NoError(t, err)
	require.Len(t, result.Data, 1)
	assert.Equal(t, "acme", result.Data[0].Name)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTenantRepository_FindPaginated_Search(t *testing.T) {
	db, mock := newMockGormDB(t)
	term := "zebra"

	// One search box ORs the name, display name and description, in one group.
	mock.ExpectQuery(`SELECT count\(\*\) FROM "tenants" WHERE \(\(LOWER\(name\) LIKE .* OR LOWER\(display_name\) LIKE .* OR LOWER\(description\) LIKE .*\)\)`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT \* FROM "tenants" WHERE \(\(LOWER\(name\) LIKE .* OR LOWER\(display_name\) LIKE .* OR LOWER\(description\) LIKE .*\)\)`).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_id"}))

	_, err := NewTenantRepository(db).FindPaginated(context.Background(), TenantRepositoryGetFilter{Search: &term, Page: 1, Limit: 10})

	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTenantRepository_Mutations(t *testing.T) {
	t.Run("SetStatusByUUID updates status", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		tenantUUID := uuid.New()
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "tenants" SET "status"=\$1,"updated_at"=\$2 WHERE tenant_uuid = \$3 AND "tenants"."deleted_at" IS NULL`).
			WithArgs("inactive", sqlmock.AnyArg(), tenantUUID).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := NewTenantRepository(db).SetStatusByUUID(context.Background(), tenantUUID, "inactive")

		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestTenantRepository_DeleteCascade(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`SELECT set_config\('maintainerd\.allow_auth_event_delete', \$1, true\)`).
			WithArgs("tenant_delete").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`DELETE FROM webhook_endpoint_events WHERE webhook_endpoint_id IN`).
			WithArgs(int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE "tenant_members" SET "deleted_at"=\$1 WHERE tenant_id = \$2 AND "tenant_members"."deleted_at" IS NULL`).
			WithArgs(sqlmock.AnyArg(), int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectExec(`DELETE FROM "tenant_settings" WHERE tenant_id = \$1`).
			WithArgs(int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
			return NewTenantRepository(db).DeleteCascade(ctx, 10, []any{&TenantMember{}, &TenantSetting{}})
		})

		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("delete error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`SELECT set_config\('maintainerd\.allow_auth_event_delete', \$1, true\)`).
			WithArgs("tenant_delete").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`DELETE FROM webhook_endpoint_events WHERE webhook_endpoint_id IN`).
			WithArgs(int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE "tenant_members" SET "deleted_at"=\$1 WHERE tenant_id = \$2 AND "tenant_members"."deleted_at" IS NULL`).
			WithArgs(sqlmock.AnyArg(), int64(10)).
			WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectExec(`DELETE FROM "tenant_settings" WHERE tenant_id = \$1`).
			WithArgs(int64(10)).
			WillReturnError(assert.AnError)
		mock.ExpectRollback()

		err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
			return NewTenantRepository(db).DeleteCascade(ctx, 10, []any{&TenantMember{}, &TenantSetting{}})
		})

		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
