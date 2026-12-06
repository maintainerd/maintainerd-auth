package auditlog

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
)

// R17: a service that records inside database.RunInTx gets its audit row in
// the same transaction as the change; the backstops learn of the row only once
// it has committed.
func TestManagementAuditLogger_WritesInsideTheBusinessTransaction(t *testing.T) {
	entry := LogEntry{TenantID: 1, Action: "thing.update", ResourceType: "thing", ResourceID: "t1"}
	insertAudit := `INSERT INTO "management_audit_log"`
	returning := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"management_audit_log_id", "management_audit_log_uuid"}).AddRow(1, uuid.New())
	}

	t.Run("the row commits with the change", func(t *testing.T) {
		db, mock := newAuditLogMockGormDB(t)
		logger := NewManagementAuditLogger(NewManagementAuditLogRepository(db))
		ctx, trail := middleware.WithAuditTrail(context.Background())

		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE things`).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`SAVEPOINT`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(insertAudit).WillReturnRows(returning())
		mock.ExpectCommit()

		err := database.RunInTx(ctx, db, func(txCtx context.Context) error {
			if err := database.Conn(txCtx, db).Exec(`UPDATE things SET x = 1`).Error; err != nil {
				return err
			}
			require.NoError(t, logger.Log(txCtx, entry))
			assert.False(t, trail.Written(), "not claimed before the commit")
			return nil
		})
		require.NoError(t, err)
		assert.True(t, trail.Written())
	})

	t.Run("a failed audit insert does not abort the change", func(t *testing.T) {
		db, mock := newAuditLogMockGormDB(t)
		logger := NewManagementAuditLogger(NewManagementAuditLogRepository(db))
		ctx, trail := middleware.WithAuditTrail(context.Background())

		mock.ExpectBegin()
		mock.ExpectExec(`SAVEPOINT`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(insertAudit).WillReturnError(errors.New("audit table gone"))
		mock.ExpectExec(`ROLLBACK TO SAVEPOINT`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectCommit()

		err := database.RunInTx(ctx, db, func(txCtx context.Context) error {
			assert.Error(t, logger.Log(txCtx, entry))
			return nil
		})
		require.NoError(t, err)
		assert.False(t, trail.Written(), "no row, so the backstop still writes its floor row")
	})

	t.Run("a rolled-back change takes its row with it", func(t *testing.T) {
		db, mock := newAuditLogMockGormDB(t)
		logger := NewManagementAuditLogger(NewManagementAuditLogRepository(db))
		ctx, trail := middleware.WithAuditTrail(context.Background())

		mock.ExpectBegin()
		mock.ExpectExec(`SAVEPOINT`).WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(insertAudit).WillReturnRows(returning())
		mock.ExpectRollback()

		err := database.RunInTx(ctx, db, func(txCtx context.Context) error {
			require.NoError(t, logger.Log(txCtx, entry))
			return errors.New("later step failed")
		})
		require.Error(t, err)
		assert.False(t, trail.Written(), "the backstop still records the failed request")
	})

	t.Run("outside a transaction the row is written on its own", func(t *testing.T) {
		db, mock := newAuditLogMockGormDB(t)
		logger := NewManagementAuditLogger(NewManagementAuditLogRepository(db))
		ctx, trail := middleware.WithAuditTrail(context.Background())

		mock.ExpectBegin()
		mock.ExpectQuery(insertAudit).WillReturnRows(returning())
		mock.ExpectCommit()

		require.NoError(t, logger.Log(ctx, entry))
		assert.True(t, trail.Written())
	})
}
