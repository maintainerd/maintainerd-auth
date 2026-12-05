package iam

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func policyVersionHistoryRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"policy_version_history_id", "policy_version_history_uuid", "tenant_id", "policy_id", "version_number",
		"name", "document", "policy_version", "snapshot_at",
	}).AddRow(int64(5), testResourceUUID.String(), tenantID, int64(42), 3, "storage-writer", []byte(`{"version":"v1"}`), "v1", time.Now())
}

func TestPolicyVersionHistoryRepository(t *testing.T) {
	ctx := context.Background()

	t.Run("constructor and WithTx bind the given handle", func(t *testing.T) {
		db, _ := newMockGormDB(t)
		repo := NewPolicyVersionHistoryRepository(db)
		require.NotNil(t, repo)
		tx := db.Session(&gorm.Session{})
		bound := repo.WithTx(tx)
		assert.Same(t, tx, bound.(*policyVersionHistoryRepository).db)
		assert.Same(t, db, repo.(*policyVersionHistoryRepository).db, "WithTx does not mutate the original")
	})

	t.Run("Create inserts the snapshot and returns it", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "policy_version_history"`).
			WillReturnRows(sqlmock.NewRows([]string{"policy_version_history_id", "snapshot_at"}).AddRow(int64(5), time.Now()))
		mock.ExpectCommit()
		entry := &PolicyVersionHistory{TenantID: tenantID, PolicyID: 42, VersionNumber: 3, Name: "storage-writer",
			Document: datatypes.JSON(`{}`), PolicyVersion: "v1"}

		got, err := NewPolicyVersionHistoryRepository(db).Create(ctx, entry)
		require.NoError(t, err)
		assert.Same(t, entry, got)
		assert.Equal(t, int64(5), got.PolicyVersionHistoryID)
		assert.NotEqual(t, uuid.Nil, got.PolicyVersionHistoryUUID, "BeforeCreate assigns the uuid")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Create error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "policy_version_history"`).WillReturnError(errors.New("immutable"))
		mock.ExpectRollback()

		got, err := NewPolicyVersionHistoryRepository(db).Create(ctx, &PolicyVersionHistory{PolicyID: 42})
		require.EqualError(t, err, "immutable")
		assert.Nil(t, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("NextVersionNumber is MAX+1 for the policy", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT COALESCE\(MAX\(version_number\), 0\) \+ 1 FROM "policy_version_history" WHERE policy_id = \$1`).
			WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"next"}).AddRow(4))
		mock.ExpectQuery(`SELECT COALESCE`).WillReturnError(errors.New("db error"))
		repo := NewPolicyVersionHistoryRepository(db)

		n, err := repo.NextVersionNumber(ctx, 42)
		require.NoError(t, err)
		assert.Equal(t, 4, n)
		n, err = repo.NextVersionNumber(ctx, 42)
		require.EqualError(t, err, "db error")
		assert.Zero(t, n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByPolicyIDPaginated lists the policy's snapshots newest first", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "policy_version_history" WHERE policy_id = \$1`).
			WithArgs(int64(42)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(11)))
		mock.ExpectQuery(`SELECT \* FROM "policy_version_history" WHERE policy_id = \$1 ORDER BY version_number DESC LIMIT \$2 OFFSET \$3`).
			WithArgs(int64(42), 5, 5).WillReturnRows(policyVersionHistoryRows())

		got, err := NewPolicyVersionHistoryRepository(db).FindByPolicyIDPaginated(ctx, 42, 2, 5)
		require.NoError(t, err)
		require.Len(t, got.Data, 1)
		assert.Equal(t, 3, got.Data[0].VersionNumber)
		assert.Equal(t, int64(11), got.Total)
		assert.Equal(t, 2, got.Page)
		assert.Equal(t, 5, got.Limit)
		assert.Equal(t, 3, got.TotalPages)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByPolicyIDPaginated error is returned", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "policy_version_history"`).WillReturnError(errors.New("count failed"))

		got, err := NewPolicyVersionHistoryRepository(db).FindByPolicyIDPaginated(ctx, 42, 1, 5)
		require.EqualError(t, err, "count failed")
		assert.Nil(t, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("FindByPolicyIDAndVersion", func(t *testing.T) {
		const q = `SELECT \* FROM "policy_version_history" WHERE policy_id = \$1 AND version_number = \$2`
		t.Run("found", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(q).WithArgs(int64(42), 3, 1).WillReturnRows(policyVersionHistoryRows())
			got, err := NewPolicyVersionHistoryRepository(db).FindByPolicyIDAndVersion(ctx, 42, 3)
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, "storage-writer", got.Name)
			assert.Equal(t, int64(42), got.PolicyID)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run("not found is nil, nil", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(q).WillReturnError(gorm.ErrRecordNotFound)
			got, err := NewPolicyVersionHistoryRepository(db).FindByPolicyIDAndVersion(ctx, 42, 3)
			require.NoError(t, err)
			assert.Nil(t, got)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run("db error is returned", func(t *testing.T) {
			db, mock := newMockGormDB(t)
			mock.ExpectQuery(q).WillReturnError(errors.New("db error"))
			got, err := NewPolicyVersionHistoryRepository(db).FindByPolicyIDAndVersion(ctx, 42, 3)
			require.EqualError(t, err, "db error")
			assert.Nil(t, got)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	})
}
