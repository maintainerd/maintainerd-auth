package iam

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func serviceRows(values ...driver.Value) *sqlmock.Rows {
	if len(values) == 0 {
		values = []driver.Value{int64(1), testResourceUUID.String(), "service", "Service", "desc", "v1", "active", false, time.Now(), time.Now()}
	}
	return sqlmock.NewRows([]string{
		"service_id", "service_uuid", "name", "display_name", "description", "version", "status", "is_system", "created_at", "updated_at",
	}).AddRow(values...)
}

func TestServiceRepository(t *testing.T) {
	t.Run("constructor", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		repo := NewServiceRepository(db)
		require.NotNil(t, repo)
	})

	t.Run("name lookups success not found and error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		for i := 0; i < 2; i++ {
			expectAnySelect(mock, "services").WillReturnRows(serviceRows())
			expectAnySelect(mock, "services").WillReturnError(gorm.ErrRecordNotFound)
			expectAnySelect(mock, "services").WillReturnError(errors.New("db error"))
		}
		repo := NewServiceRepository(db)

		for _, run := range []func() (*Service, error){
			func() (*Service, error) { return repo.FindByName(context.Background(), "service") },
			func() (*Service, error) { return repo.FindByNameAndTenantID(context.Background(), "service", tenantID) },
		} {
			got, err := run()
			require.NoError(t, err)
			require.NotNil(t, got)
			got, err = run()
			require.NoError(t, err)
			assert.Nil(t, got)
			got, err = run()
			require.Error(t, err)
			assert.Nil(t, got)
		}
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByTenantID returns rows", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectAnySelect(mock, "services").WillReturnRows(serviceRows())

		got, err := NewServiceRepository(db).FindByTenantID(context.Background(), tenantID)

		require.NoError(t, err)
		assert.Len(t, got, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindPaginated applies filters", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectAnyCount(mock, "services").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		expectAnySelect(mock, "services").WillReturnRows(serviceRows())
		name := "service"
		flag := true

		got, err := NewServiceRepository(db).FindPaginated(context.Background(), ServiceRepositoryGetFilter{
			Name: &name, DisplayName: &name, Description: &name, Version: &name, TenantID: ptrInt64(tenantID),
			Status: []string{"active"}, IsSystem: &flag, Page: 1, Limit: 10,
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Len(t, got.Data, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindServicesByPolicyUUID applies filters", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		// One COUNT, the paginator's: the repository's own duplicate is gone (D2).
		expectAnyCount(mock, "services").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		expectAnySelect(mock, "services").WillReturnRows(serviceRows())
		name := "service"
		flag := true

		scopedTenantID := tenantID

		got, err := NewServiceRepository(db).FindServicesByPolicyUUID(context.Background(), testResourceUUID, ServiceRepositoryGetFilter{
			Name: &name, DisplayName: &name, Description: &name, Version: &name, Status: []string{"active"},
			IsSystem: &flag, TenantID: &scopedTenantID, Page: 1, Limit: 10,
		})

		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Len(t, got.Data, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// This query previously had no tenant predicate at all, so an unscoped call
	// leaked another tenant's services through GET /policies/{uuid}/services. It is
	// now refused before it reaches the database, as in FindPaginated.
	t.Run("FindServicesByPolicyUUID refuses an unscoped call", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		zero := int64(0)

		for _, filter := range []ServiceRepositoryGetFilter{{}, {TenantID: &zero}} {
			got, err := NewServiceRepository(db).FindServicesByPolicyUUID(context.Background(), testResourceUUID, filter)

			require.ErrorContains(t, err, "tenant_id is required")
			assert.Nil(t, got)
		}
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindServicesByPolicyUUID count error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectAnyCount(mock, "services").WillReturnError(errors.New("count error"))
		scopedTenantID := tenantID

		got, err := NewServiceRepository(db).FindServicesByPolicyUUID(context.Background(), testResourceUUID, ServiceRepositoryGetFilter{TenantID: &scopedTenantID})

		require.Error(t, err)
		assert.Nil(t, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("SetStatusByUUID updates and CountPoliciesByServiceID counts", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		expectAnyUpdate(mock, "services").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		expectAnyCount(mock, "service_policies").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

		repo := NewServiceRepository(db)
		require.NoError(t, repo.SetStatusByUUID(context.Background(), testResourceUUID, tenantID, "active"))
		count, err := repo.CountPoliciesByServiceID(context.Background(), 1)
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func ptrInt64(v int64) *int64 { return &v }

func TestServiceRepository_CountByStatus(t *testing.T) {
	const q = `SELECT count\(\*\) FROM "services" WHERE `
	t.Run("all live rows in the tenant", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q + `tenant_id = \$1 AND "services"."deleted_at" IS NULL$`).
			WithArgs(int64(9)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
		n, err := NewServiceRepository(db).CountByStatus(context.Background(), 9, "")
		require.NoError(t, err)
		assert.Equal(t, int64(4), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("one status", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q+`status = \$1 AND tenant_id = \$2 AND "services"."deleted_at" IS NULL$`).
			WithArgs("active", int64(9)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		n, err := NewServiceRepository(db).CountByStatus(context.Background(), 9, "active")
		require.NoError(t, err)
		assert.Equal(t, int64(3), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WillReturnError(errors.New("db down"))
		_, err := NewServiceRepository(db).CountByStatus(context.Background(), 9, "active")
		require.Error(t, err)
	})
}

func TestServiceRepository_FindNameByID(t *testing.T) {
	const q = `SELECT "name" FROM "services" WHERE service_id = \$1 AND tenant_id = \$2 AND "services"."deleted_at" IS NULL LIMIT \$3`
	t.Run("the tenant's live service", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WithArgs(int64(5), int64(4), 1).WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("orders"))
		name, err := NewServiceRepository(db).FindNameByID(context.Background(), 5, 4)
		require.NoError(t, err)
		assert.Equal(t, "orders", name)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("no such service is empty", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows([]string{"name"}))
		name, err := NewServiceRepository(db).FindNameByID(context.Background(), 5, 4)
		require.NoError(t, err)
		assert.Empty(t, name)
	})
	t.Run("query error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(q).WillReturnError(errors.New("db down"))
		_, err := NewServiceRepository(db).FindNameByID(context.Background(), 5, 4)
		require.Error(t, err)
	})
}

// IAM-041: the duplicate-name lookup ignores case.
func TestServiceRepository_FindByNameAndTenantID_CaseInsensitive(t *testing.T) {
	db, mock := newMockGormDB(t)
	mock.ExpectQuery(`LOWER\(services\.name\) = LOWER\(\$1\)`).WithArgs("QA-SVC-X", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnError(gorm.ErrRecordNotFound)
	got, err := NewServiceRepository(db).FindByNameAndTenantID(context.Background(), "QA-SVC-X", int64(1))
	require.NoError(t, err)
	assert.Nil(t, got)
	assert.NoError(t, mock.ExpectationsWereMet())
}
