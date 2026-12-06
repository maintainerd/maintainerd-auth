package event

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newEventMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return db, mock
}

// inOneTx runs fn in database.RunInTx and checks that every statement ran in
// that one transaction: one BEGIN, the statements, one COMMIT (ADR-0005).
func inOneTx(t *testing.T, db *gorm.DB, mock sqlmock.Sqlmock, fn func(ctx context.Context) error) {
	t.Helper()
	mock.ExpectCommit()
	require.NoError(t, database.RunInTx(context.Background(), db, fn))
	require.NoError(t, mock.ExpectationsWereMet())
}

func noRows() *sqlmock.Rows { return sqlmock.NewRows([]string{"id"}) }

func TestOutboxRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewOutboxRepository(db)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE is_published`).WillReturnRows(noRows())
	mock.ExpectQuery(`UPDATE integration_event_outbox SET claimed_at`).WillReturnRows(noRows())
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE tenant_id`).WillReturnRows(noRows())
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE event_id`).WillReturnRows(noRows())
	mock.ExpectExec(`UPDATE "integration_event_outbox" SET "webhook_delivered_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "integration_event_outbox" SET "broker_published_at"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "integration_event_outbox" SET "is_published"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "integration_event_outbox" WHERE created_at`).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`DELETE FROM "integration_event_outbox" WHERE subject_uuid`).WillReturnResult(sqlmock.NewResult(0, 3))

	inOneTx(t, db, mock, func(ctx context.Context) error {
		_, err := repo.FindUnpublished(ctx, 10)
		require.NoError(t, err)
		_, err = repo.ClaimUnpublished(ctx, 10)
		require.NoError(t, err)
		_, err = repo.FindByTenantID(ctx, 1)
		require.NoError(t, err)
		row, err := repo.FindByEventID(ctx, uuid.New())
		require.NoError(t, err)
		require.Nil(t, row, "a missing event is (nil, nil)")
		require.NoError(t, repo.MarkWebhookDelivered(ctx, 1))
		require.NoError(t, repo.MarkBrokerPublished(ctx, 1))
		require.NoError(t, repo.MarkPublished(ctx, 1))
		n, err := repo.DeleteOlderThan(ctx, time.Now())
		require.NoError(t, err)
		require.Equal(t, int64(2), n)
		n, err = repo.DeleteBySubjectUUID(ctx, uuid.New())
		require.NoError(t, err)
		require.Equal(t, int64(3), n)
		return nil
	})
}

func TestEventTypeRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewEventTypeRepository(db)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "event_types" WHERE is_active = \$1.*ORDER BY key ASC`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_types" WHERE is_active = \$1 AND tenant_id`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_types" WHERE key = \$1`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_types" WHERE key = \$1 AND tenant_id`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_types" WHERE key IN`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_types" WHERE category = \$1`).WillReturnRows(noRows())

	inOneTx(t, db, mock, func(ctx context.Context) error {
		_, err := repo.FindAllActive(ctx)
		require.NoError(t, err)
		_, err = repo.FindActiveByTenantID(ctx, 1)
		require.NoError(t, err)
		et, err := repo.FindByKey(ctx, "user.created")
		require.NoError(t, err)
		require.Nil(t, et)
		et, err = repo.FindByKeyAndTenantID(ctx, "user.created", 1)
		require.NoError(t, err)
		require.Nil(t, et)
		_, err = repo.FindByKeys(ctx, []string{"user.created"})
		require.NoError(t, err)
		_, err = repo.FindByCategory(ctx, "user")
		return err
	})
}

func TestTenantEventTypeRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewTenantEventTypeRepository(db)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "tenant_event_types" WHERE tenant_id`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "tenant_event_types" WHERE event_type_id = \$1`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "tenant_event_types" WHERE enabled = \$1`).WillReturnRows(noRows())
	mock.ExpectQuery(`SELECT event_types.key FROM "tenant_event_types" JOIN event_types`).WillReturnRows(sqlmock.NewRows([]string{"key"}).AddRow("user.created"))

	inOneTx(t, db, mock, func(ctx context.Context) error {
		_, err := repo.FindByTenantID(ctx, 1)
		require.NoError(t, err)
		tet, err := repo.FindByTenantIDAndEventTypeID(ctx, 1, 2)
		require.NoError(t, err)
		require.Nil(t, tet)
		_, err = repo.FindDisabledByTenantID(ctx, 1)
		require.NoError(t, err)
		keys, err := repo.FindDisabledKeysByTenantID(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, []string{"user.created"}, keys)
		return nil
	})
}

func TestEventRouteRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewEventRouteRepository(db)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM "event_routes" WHERE tenant_id.*ORDER BY created_at ASC`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_routes" WHERE enabled = \$1`).WillReturnRows(noRows())
	mock.ExpectQuery(`FROM "event_routes" WHERE event_type_id = \$1`).WillReturnRows(noRows())

	inOneTx(t, db, mock, func(ctx context.Context) error {
		_, err := repo.FindByTenantID(ctx, 1)
		require.NoError(t, err)
		_, err = repo.FindEnabledByTenantID(ctx, 1)
		require.NoError(t, err)
		r, err := repo.FindByTenantIDAndEventTypeID(ctx, 1, 2)
		require.NoError(t, err)
		require.Nil(t, r)
		return nil
	})
}
