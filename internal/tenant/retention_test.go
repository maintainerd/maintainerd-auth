package tenant

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTenantRetentionRunner(t *testing.T) {
	t.Run("nil purger returns", func(t *testing.T) {
		StartRetentionRunner(context.Background(), freeLock, nil, 0, 0)
	})

	t.Run("runs once then exits on cancelled context", func(t *testing.T) {
		db, mock := newMockGormDB(t)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		StartRetentionRunner(ctx, freeLock, NewRetentionStore(db), 0, 0)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("runTenantRetention purges each expired tenant in its own transaction", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectExpired(mock, 7, 8)
		// One tenant failing must not keep the other (DAT-006).
		expectPurge(mock, 7, assert.AnError)
		expectPurge(mock, 8, nil)
		// Expired slug tombstones are pruned (MTN-018).
		mock.ExpectExec(`DELETE FROM tenant_slug_history WHERE released_at < \$1`).WillReturnResult(sqlmock.NewResult(0, 1))

		runTenantRetention(context.Background(), NewRetentionStore(db), time.Hour)

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("loop runs retention on tick and exits on context cancellation", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		expectExpired(mock)

		ctx, cancel := context.WithCancel(context.Background())
		ticks := make(chan time.Time)
		done := make(chan struct{})
		go func() {
			runTenantRetentionLoop(ctx, func() { runTenantRetention(ctx, NewRetentionStore(db), time.Hour) }, ticks)
			close(done)
		}()

		ticks <- time.Now()
		require.Eventually(t, func() bool {
			return mock.ExpectationsWereMet() == nil
		}, time.Second, time.Millisecond)
		cancel()
		<-done

		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("runTenantRetention logs and returns on lookup error", func(t *testing.T) {
		db, mock := newMockGormDB(t)
		mock.ExpectQuery(`SELECT "tenant_id" FROM "tenants"`).WillReturnError(assert.AnError)

		runTenantRetention(context.Background(), NewRetentionStore(db), time.Hour)

		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func expectExpired(mock sqlmock.Sqlmock, ids ...int64) {
	rows := sqlmock.NewRows([]string{"tenant_id"})
	for _, id := range ids {
		rows.AddRow(id)
	}
	mock.ExpectQuery(`SELECT "tenant_id" FROM "tenants" WHERE deleted_at IS NOT NULL AND deleted_at < \$1 AND is_system = false`).
		WithArgs(sqlmock.AnyArg()).WillReturnRows(rows)
}

func expectPurge(mock sqlmock.Sqlmock, id int64, err error) {
	mock.ExpectBegin()
	for _, guc := range purgeGUCs {
		mock.ExpectExec(`SELECT set_config`).WithArgs(guc).WillReturnResult(sqlmock.NewResult(0, 0))
	}
	del := mock.ExpectExec(`DELETE FROM "tenants" WHERE tenant_id = \$1 AND is_system = false`).WithArgs(id)
	if err != nil {
		del.WillReturnError(err)
		mock.ExpectRollback()
		return
	}
	del.WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}
