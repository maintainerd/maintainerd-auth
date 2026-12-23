package federation

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newFederationMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return db, mock
}

// The repository reaches the database through Conn(ctx), so inside
// database.RunInTx it joins the one transaction (ADR-0005).
func TestWorkloadIdentityFederationRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newFederationMockDB(t)

	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "workload_identity_federations"`).WillReturnRows(sqlmock.NewRows([]string{"workload_identity_federation_id"}))
	mock.ExpectQuery(`SELECT count\(\*\) FROM "workload_identity_federations"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`FROM "workload_identity_federations"`).WillReturnRows(sqlmock.NewRows([]string{"workload_identity_federation_id"}))
	mock.ExpectCommit()

	repo := NewWorkloadIdentityFederationRepository(db)
	tenantID := int64(1)
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		if _, err := repo.FindActiveByIssuer(ctx, "https://issuer.test"); err != nil {
			return err
		}
		_, err := repo.FindPaginated(ctx, WorkloadIdentityFederationRepositoryGetFilter{TenantID: &tenantID, Page: 1, Limit: 10})
		return err
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestWorkloadIdentityFederationRepository_FindByUUIDAndTenantID(t *testing.T) {
	id := uuid.New()

	t.Run("found inside RunInTx", func(t *testing.T) {
		db, mock := newFederationMockDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`SELECT \* FROM "workload_identity_federations" WHERE workload_identity_federation_uuid = \$1 AND tenant_id = \$2 AND "workload_identity_federations"\."deleted_at" IS NULL`).
			WithArgs(id, int64(3), 1).
			WillReturnRows(sqlmock.NewRows([]string{"workload_identity_federation_id", "tenant_id", "name"}).AddRow(1, int64(3), "ci"))
		mock.ExpectCommit()

		err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
			f, err := NewWorkloadIdentityFederationRepository(db).FindByUUIDAndTenantID(ctx, id, 3)
			require.NoError(t, err)
			require.NotNil(t, f)
			assert.Equal(t, "ci", f.Name)
			return nil
		})
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found is nil, nil", func(t *testing.T) {
		db, mock := newFederationMockDB(t)
		mock.ExpectQuery(`FROM "workload_identity_federations"`).WillReturnRows(sqlmock.NewRows([]string{"workload_identity_federation_id"}))

		f, err := NewWorkloadIdentityFederationRepository(db).FindByUUIDAndTenantID(context.Background(), id, 3)
		require.NoError(t, err)
		assert.Nil(t, f)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error", func(t *testing.T) {
		db, mock := newFederationMockDB(t)
		mock.ExpectQuery(`FROM "workload_identity_federations"`).WillReturnError(assert.AnError)

		f, err := NewWorkloadIdentityFederationRepository(db).FindByUUIDAndTenantID(context.Background(), id, 3)
		require.ErrorIs(t, err, assert.AnError)
		assert.Nil(t, f)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestWorkloadIdentityFederationRepository_FindPaginated(t *testing.T) {
	t.Run("tenant id is required", func(t *testing.T) {
		db, mock := newFederationMockDB(t)
		res, err := NewWorkloadIdentityFederationRepository(db).FindPaginated(context.Background(), WorkloadIdentityFederationRepositoryGetFilter{Page: 1, Limit: 10})
		require.EqualError(t, err, "tenant_id is required")
		assert.Nil(t, res)
		require.NoError(t, mock.ExpectationsWereMet(), "no query without a tenant")
	})

	t.Run("filters are tenant scoped", func(t *testing.T) {
		db, mock := newFederationMockDB(t)
		tenantID := int64(3)
		name := "ci"
		active := true
		mock.ExpectQuery(`SELECT count\(\*\) FROM "workload_identity_federations" WHERE LOWER\(name\) LIKE \$1 AND is_active = \$2 AND tenant_id = \$3`).
			WithArgs("%ci%", true, tenantID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery(`SELECT \* FROM "workload_identity_federations" WHERE LOWER\(name\) LIKE \$1 AND is_active = \$2 AND tenant_id = \$3 .*ORDER BY name ASC LIMIT \$4`).
			WithArgs("%ci%", true, tenantID, 10).
			WillReturnRows(sqlmock.NewRows([]string{"workload_identity_federation_id", "tenant_id", "name"}).AddRow(1, tenantID, "ci-deploy"))

		res, err := NewWorkloadIdentityFederationRepository(db).FindPaginated(context.Background(), WorkloadIdentityFederationRepositoryGetFilter{
			TenantID: &tenantID, Name: &name, IsActive: &active, Page: 1, Limit: 10, SortBy: "name", SortOrder: "asc",
		})
		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, int64(1), res.Total)
		require.Len(t, res.Data, 1)
		assert.Equal(t, "ci-deploy", res.Data[0].Name)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// IAM-043: a client delete removes its federations in the delete's transaction,
// as a soft delete scoped to the tenant and the client.
func TestWorkloadIdentityFederationRepository_DeleteByClientID(t *testing.T) {
	db, mock := newFederationMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "workload_identity_federations" SET "deleted_at"=\$1 WHERE client_id = \$2 AND tenant_id = \$3 AND "workload_identity_federations"\."deleted_at" IS NULL`).
		WithArgs(sqlmock.AnyArg(), int64(9), int64(4)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	repo := NewWorkloadIdentityFederationRepository(db)
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		return repo.DeleteByClientID(ctx, 4, 9)
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
