package webhook

import (
	"context"
	"database/sql/driver"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebhookEndpointRepository_CountByTenantID(t *testing.T) {
	const query = `SELECT count\(\*\) FROM "webhook_endpoints" WHERE tenant_id = \$1 AND "webhook_endpoints"."deleted_at" IS NULL`

	t.Run("success", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(query).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(12))

		n, err := NewWebhookEndpointRepository(db).CountByTenantID(context.Background(), 1)

		require.NoError(t, err)
		assert.Equal(t, int64(12), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(query).WithArgs(int64(1)).WillReturnError(assert.AnError)

		_, err := NewWebhookEndpointRepository(db).CountByTenantID(context.Background(), 1)

		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestWebhookEndpointRepository_IncrementConsecutiveFailures(t *testing.T) {
	const update = `UPDATE "webhook_endpoints" SET "consecutive_failures"=consecutive_failures \+ 1 WHERE webhook_endpoint_id = \$1 AND "webhook_endpoints"."deleted_at" IS NULL RETURNING "consecutive_failures"`
	// GORM's trailing Scan re-reads the row after the UPDATE (the RETURNING
	// value lands in the Model, not in the Scan target), so the counter comes
	// from this SELECT.
	const reread = `SELECT \* FROM "webhook_endpoints" WHERE webhook_endpoint_id = \$1 AND "webhook_endpoints"."deleted_at" IS NULL`

	t.Run("returns the new counter", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(update).WithArgs(int64(4)).WillReturnRows(sqlmock.NewRows([]string{"consecutive_failures"}).AddRow(7))
		mock.ExpectCommit()
		mock.ExpectQuery(reread).WithArgs(int64(4)).WillReturnRows(sqlmock.NewRows([]string{"webhook_endpoint_id", "consecutive_failures"}).AddRow(4, 7))

		n, err := NewWebhookEndpointRepository(db).IncrementConsecutiveFailures(context.Background(), 4)

		require.NoError(t, err)
		assert.Equal(t, 7, n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("update error returns zero without re-reading", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(update).WithArgs(int64(4)).WillReturnError(assert.AnError)
		mock.ExpectRollback()

		n, err := NewWebhookEndpointRepository(db).IncrementConsecutiveFailures(context.Background(), 4)

		require.ErrorIs(t, err, assert.AnError)
		assert.Zero(t, n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("re-read error returns zero", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectQuery(update).WithArgs(int64(4)).WillReturnRows(sqlmock.NewRows([]string{"consecutive_failures"}).AddRow(7))
		mock.ExpectCommit()
		mock.ExpectQuery(reread).WithArgs(int64(4)).WillReturnError(assert.AnError)

		n, err := NewWebhookEndpointRepository(db).IncrementConsecutiveFailures(context.Background(), 4)

		require.ErrorIs(t, err, assert.AnError)
		assert.Zero(t, n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestWebhookEndpointRepository_CounterUpdates(t *testing.T) {
	cases := map[string]struct {
		query string
		args  []driver.Value
		call  func(WebhookEndpointRepository) error
	}{
		"ResetConsecutiveFailures": {
			query: `UPDATE "webhook_endpoints" SET "consecutive_failures"=\$1 WHERE \(webhook_endpoint_id = \$2 AND consecutive_failures > 0\) AND "webhook_endpoints"."deleted_at" IS NULL`,
			args:  []driver.Value{0, int64(4)},
			call: func(r WebhookEndpointRepository) error {
				return r.ResetConsecutiveFailures(context.Background(), 4)
			},
		},
		"Quarantine": {
			query: `UPDATE "webhook_endpoints" SET "status"=\$1,"updated_at"=\$2 WHERE webhook_endpoint_id = \$3 AND "webhook_endpoints"."deleted_at" IS NULL`,
			args:  []driver.Value{"quarantined", sqlmock.AnyArg(), int64(4)},
			call: func(r WebhookEndpointRepository) error {
				return r.Quarantine(context.Background(), 4)
			},
		},
	}
	for name, tc := range cases {
		t.Run(name+" success", func(t *testing.T) {
			db, mock := newWebhookEndpointMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(tc.query).WithArgs(tc.args...).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			require.NoError(t, tc.call(NewWebhookEndpointRepository(db)))
			assert.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run(name+" exec error", func(t *testing.T) {
			db, mock := newWebhookEndpointMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(tc.query).WithArgs(tc.args...).WillReturnError(assert.AnError)
			mock.ExpectRollback()

			require.ErrorIs(t, tc.call(NewWebhookEndpointRepository(db)), assert.AnError)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
