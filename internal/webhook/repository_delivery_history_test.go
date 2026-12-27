package webhook

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func deliveryHistoryRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"delivery_history_id", "delivery_history_uuid", "webhook_endpoint_id", "event_id", "event_type", "tenant_id", "attempt_count", "final_status"})
}

// The repository reaches the database through Conn(ctx), so it joins the
// transaction database.RunInTx puts in ctx (ADR-0005).
func TestDeliveryHistoryRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newWebhookEndpointMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "webhook_delivery_history" WHERE webhook_endpoint_id = \$1`).
		WithArgs(int64(3), 5).
		WillReturnRows(deliveryHistoryRows())
	mock.ExpectRollback()

	errStop := errors.New("stop")
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		if _, err := NewDeliveryHistoryRepository(db).FindByEndpointID(ctx, 3, 5); err != nil {
			return err
		}
		return errStop
	})

	require.ErrorIs(t, err, errStop, "the query ran inside the transaction, which then rolled back")
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryHistoryRepository_FindByEndpointID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "webhook_delivery_history" WHERE webhook_endpoint_id = \$1 ORDER BY created_at DESC LIMIT \$2`).
			WithArgs(int64(3), 5).
			WillReturnRows(deliveryHistoryRows().AddRow(9, uuid.New(), 3, uuid.New(), "user.created", 1, 2, "pending"))

		rows, err := NewDeliveryHistoryRepository(db).FindByEndpointID(context.Background(), 3, 5)

		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, int64(9), rows[0].DeliveryHistoryID)
		assert.Equal(t, "pending", rows[0].FinalStatus)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "webhook_delivery_history"`).WillReturnError(assert.AnError)

		_, err := NewDeliveryHistoryRepository(db).FindByEndpointID(context.Background(), 3, 5)

		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDeliveryHistoryRepository_MoveToDeadLetter(t *testing.T) {
	for name, execErr := range map[string]error{"success": nil, "exec error": assert.AnError} {
		t.Run(name, func(t *testing.T) {
			db, mock := newWebhookEndpointMockGormDB(t)
			mock.ExpectBegin()
			exp := mock.ExpectExec(`UPDATE "webhook_delivery_history" SET "error_reason"=\$1,"final_status"=\$2,"response_summary"=\$3,"updated_at"=\$4 WHERE delivery_history_id = \$5`).
				WithArgs("gone", "dead_letter", "gone", sqlmock.AnyArg(), int64(7))
			if execErr != nil {
				exp.WillReturnError(execErr)
				mock.ExpectRollback()
			} else {
				exp.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}

			err := NewDeliveryHistoryRepository(db).MoveToDeadLetter(context.Background(), 7, "gone")

			assert.ErrorIs(t, err, execErr)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestDeliveryHistoryRepository_DeadLetterPendingByEndpoint(t *testing.T) {
	t.Run("success returns rows transitioned", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "webhook_delivery_history" SET "error_reason"=\$1,"final_status"=\$2,"response_summary"=\$3,"updated_at"=\$4 WHERE webhook_endpoint_id = \$5 AND final_status = \$6`).
			WithArgs("quarantined", "dead_letter", "quarantined", sqlmock.AnyArg(), int64(4), "pending").
			WillReturnResult(sqlmock.NewResult(0, 3))
		mock.ExpectCommit()

		n, err := NewDeliveryHistoryRepository(db).DeadLetterPendingByEndpoint(context.Background(), 4, "quarantined")

		require.NoError(t, err)
		assert.Equal(t, int64(3), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("exec error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "webhook_delivery_history"`).WillReturnError(assert.AnError)
		mock.ExpectRollback()

		n, err := NewDeliveryHistoryRepository(db).DeadLetterPendingByEndpoint(context.Background(), 4, "quarantined")

		require.ErrorIs(t, err, assert.AnError)
		assert.Zero(t, n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDeliveryHistoryRepository_UpdateAttempt(t *testing.T) {
	status := 200
	next := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("with next retry time", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "webhook_delivery_history" SET "attempt_count"=\$1,"error_reason"=\$2,"final_status"=\$3,"next_retry_time"=\$4,"response_status"=\$5,"response_summary"=\$6,"updated_at"=\$7 WHERE delivery_history_id = \$8`).
			WithArgs(2, "unexpected status 500", "pending", &next, nil, "HTTP 500", sqlmock.AnyArg(), int64(7)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := NewDeliveryHistoryRepository(db).UpdateAttempt(context.Background(), 7, 2, nil, "HTTP 500", "unexpected status 500", &next, "pending")

		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("without next retry time leaves it untouched", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "webhook_delivery_history" SET "attempt_count"=\$1,"error_reason"=\$2,"final_status"=\$3,"response_status"=\$4,"response_summary"=\$5,"updated_at"=\$6 WHERE delivery_history_id = \$7`).
			WithArgs(1, "", "success", &status, "HTTP 200", sqlmock.AnyArg(), int64(7)).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		err := NewDeliveryHistoryRepository(db).UpdateAttempt(context.Background(), 7, 1, &status, "HTTP 200", "", nil, "success")

		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("exec error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "webhook_delivery_history"`).WillReturnError(assert.AnError)
		mock.ExpectRollback()

		err := NewDeliveryHistoryRepository(db).UpdateAttempt(context.Background(), 7, 1, &status, "HTTP 200", "", nil, "success")

		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDeliveryHistoryRepository_DeleteBySubjectUUID(t *testing.T) {
	subject := uuid.New()

	t.Run("success returns rows deleted", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "webhook_delivery_history" WHERE event_id IN \(SELECT event_id FROM integration_event_outbox WHERE subject_uuid = \$1\)`).
			WithArgs(subject).
			WillReturnResult(sqlmock.NewResult(0, 4))
		mock.ExpectCommit()

		n, err := NewDeliveryHistoryRepository(db).DeleteBySubjectUUID(context.Background(), subject)

		require.NoError(t, err)
		assert.Equal(t, int64(4), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("exec error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectBegin()
		mock.ExpectExec(`DELETE FROM "webhook_delivery_history"`).WillReturnError(assert.AnError)
		mock.ExpectRollback()

		_, err := NewDeliveryHistoryRepository(db).DeleteBySubjectUUID(context.Background(), subject)

		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
