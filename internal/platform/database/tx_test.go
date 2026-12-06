package database

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openTxMock(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return db, mock
}

func insertRow(ctx context.Context, db *gorm.DB) error {
	return Conn(ctx, db).Exec(`INSERT INTO rows (row_id) VALUES (1)`).Error
}

func TestRunInTx_CommitsAndConnJoins(t *testing.T) {
	db, mock := openTxMock(t)
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO rows`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := RunInTx(context.Background(), db, func(ctx context.Context) error {
		assert.True(t, isTx(Conn(ctx, db)), "Conn must return the transaction carried by ctx")
		return insertRow(ctx, db)
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_RollsBackOnError(t *testing.T) {
	db, mock := openTxMock(t)
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO rows`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectRollback()

	boom := errors.New("boom")
	err := RunInTx(context.Background(), db, func(ctx context.Context) error {
		require.NoError(t, insertRow(ctx, db))
		return boom
	})
	require.ErrorIs(t, err, boom)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_RollsBackOnPanic(t *testing.T) {
	db, mock := openTxMock(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	assert.PanicsWithValue(t, "boom", func() {
		_ = RunInTx(context.Background(), db, func(context.Context) error { panic("boom") })
	})
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_NestedReusesOuterTransaction(t *testing.T) {
	db, mock := openTxMock(t)
	// One BEGIN and one COMMIT: the inner call opens no transaction or savepoint.
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO rows`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO rows`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := RunInTx(context.Background(), db, func(outer context.Context) error {
		if err := insertRow(outer, db); err != nil {
			return err
		}
		return RunInTx(outer, db, func(inner context.Context) error {
			assert.Same(t, outer.Value(txKey{}), inner.Value(txKey{}))
			return insertRow(inner, db)
		})
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRunInTx_NestedErrorRollsBackOuter(t *testing.T) {
	db, mock := openTxMock(t)
	mock.ExpectBegin()
	mock.ExpectRollback()

	boom := errors.New("inner")
	err := RunInTx(context.Background(), db, func(outer context.Context) error {
		return RunInTx(outer, db, func(context.Context) error { return boom })
	})
	require.ErrorIs(t, err, boom)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestConn(t *testing.T) {
	db, mock := openTxMock(t)

	t.Run("no transaction falls back to db", func(t *testing.T) {
		assert.False(t, isTx(Conn(context.Background(), db)))
	})

	t.Run("an explicitly bound transaction wins over ctx", func(t *testing.T) {
		mock.ExpectBegin()
		mock.ExpectBegin()
		mock.ExpectRollback()
		mock.ExpectRollback()
		outer := db.Begin()
		bound := db.Begin()
		ctx := context.WithValue(context.Background(), txKey{}, outer)
		got := Conn(ctx, bound)
		assert.Same(t, bound.Statement.ConnPool, got.Statement.ConnPool)
		bound.Rollback()
		outer.Rollback()
	})
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestWithoutTx(t *testing.T) {
	db, mock := openTxMock(t)
	mock.ExpectBegin()
	mock.ExpectCommit()

	require.NoError(t, RunInTx(context.Background(), db, func(ctx context.Context) error {
		detached := WithoutTx(ctx)
		assert.False(t, isTx(Conn(detached, db)), "a detached ctx reaches the pool, not the transaction")
		ran := false
		AfterCommit(detached, func() { ran = true })
		assert.True(t, ran, "a detached ctx carries no after-commit hooks")
		assert.True(t, isTx(Conn(ctx, db)), "the original ctx keeps its transaction")
		return nil
	}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBaseRepository_ConnJoinsCtxTransaction(t *testing.T) {
	db, mock := openTxMock(t)
	repo := NewBaseRepository[softRow](db, "row_uuid", "row_id")
	mock.ExpectBegin()
	mock.ExpectCommit()

	assert.False(t, isTx(repo.Conn(context.Background())))
	require.NoError(t, RunInTx(context.Background(), db, func(ctx context.Context) error {
		assert.True(t, isTx(repo.Conn(ctx)), "a repository joins the transaction ctx carries")
		return nil
	}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestAfterCommit(t *testing.T) {
	t.Run("no transaction runs at once", func(t *testing.T) {
		ran := false
		AfterCommit(context.Background(), func() { ran = true })
		assert.True(t, ran)
	})

	t.Run("runs after the outermost commit, in order", func(t *testing.T) {
		db, mock := openTxMock(t)
		mock.ExpectBegin()
		mock.ExpectCommit()
		var got []string
		err := RunInTx(context.Background(), db, func(outer context.Context) error {
			AfterCommit(outer, func() { got = append(got, "outer") })
			return RunInTx(outer, db, func(inner context.Context) error {
				AfterCommit(inner, func() { got = append(got, "inner") })
				assert.Empty(t, got, "nothing runs before the commit")
				return nil
			})
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"outer", "inner"}, got)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a rollback drops the hooks", func(t *testing.T) {
		db, mock := openTxMock(t)
		mock.ExpectBegin()
		mock.ExpectRollback()
		ran := false
		err := RunInTx(context.Background(), db, func(ctx context.Context) error {
			AfterCommit(ctx, func() { ran = true })
			return errors.New("boom")
		})
		require.Error(t, err)
		assert.False(t, ran)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("a failed commit drops the hooks", func(t *testing.T) {
		db, mock := openTxMock(t)
		mock.ExpectBegin()
		mock.ExpectCommit().WillReturnError(errors.New("commit"))
		ran := false
		err := RunInTx(context.Background(), db, func(ctx context.Context) error {
			AfterCommit(ctx, func() { ran = true })
			return nil
		})
		require.Error(t, err)
		assert.False(t, ran)
	})
}
