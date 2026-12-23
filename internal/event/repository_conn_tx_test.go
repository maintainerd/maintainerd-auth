package event

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newEventMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	return db, mock
}

// inTx runs fn inside database.RunInTx and checks the queries ran in that one
// transaction: one BEGIN before them and one COMMIT after (ADR-0005).
func inTx(t *testing.T, db *gorm.DB, mock sqlmock.Sqlmock, fn func(ctx context.Context)) {
	t.Helper()
	mock.ExpectCommit()
	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		fn(ctx)
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOutboxRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewOutboxRepository(db)
	eventID := uuid.New()
	subject := uuid.New()
	cutoff := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE is_published = \$1 ORDER BY created_at ASC LIMIT \$2`).
		WithArgs(false, 5).
		WillReturnRows(sqlmock.NewRows([]string{"outbox_id", "event_type"}).AddRow(1, EventTypeUserCreated))
	mock.ExpectQuery(`UPDATE integration_event_outbox SET claimed_at = now\(\)[\s\S]*FOR UPDATE SKIP LOCKED[\s\S]*RETURNING \*`).
		WithArgs(10).
		WillReturnRows(sqlmock.NewRows([]string{"outbox_id"}).AddRow(2).AddRow(3))
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE tenant_id = \$1 ORDER BY created_at ASC`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"outbox_id", "tenant_id"}).AddRow(4, 7))
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE event_id = \$1`).
		WithArgs(eventID, 1).
		WillReturnRows(sqlmock.NewRows([]string{"outbox_id", "event_id"}).AddRow(5, eventID))
	mock.ExpectQuery(`SELECT \* FROM "integration_event_outbox" WHERE event_id = \$1`).
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectExec(`UPDATE "integration_event_outbox" SET "webhook_delivered_at"=\$1 WHERE outbox_id = \$2`).
		WithArgs(sqlmock.AnyArg(), int64(11)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "integration_event_outbox" SET "broker_published_at"=\$1 WHERE outbox_id = \$2`).
		WithArgs(sqlmock.AnyArg(), int64(12)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "integration_event_outbox" SET "is_published"=\$1,"published_at"=\$2 WHERE outbox_id = \$3`).
		WithArgs(true, sqlmock.AnyArg(), int64(13)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "integration_event_outbox" WHERE created_at < \$1 AND is_published = \$2`).
		WithArgs(cutoff, true).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec(`DELETE FROM "integration_event_outbox" WHERE subject_uuid = \$1`).
		WithArgs(subject).
		WillReturnResult(sqlmock.NewResult(0, 2))

	inTx(t, db, mock, func(ctx context.Context) {
		rows, err := repo.FindUnpublished(ctx, 5)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, EventTypeUserCreated, rows[0].EventType)

		claimed, err := repo.ClaimUnpublished(ctx, 10)
		require.NoError(t, err)
		require.Len(t, claimed, 2)
		assert.Equal(t, int64(2), claimed[0].OutboxID)

		byTenant, err := repo.FindByTenantID(ctx, 7)
		require.NoError(t, err)
		require.Len(t, byTenant, 1)
		assert.Equal(t, int64(7), byTenant[0].TenantID)

		row, err := repo.FindByEventID(ctx, eventID)
		require.NoError(t, err)
		require.NotNil(t, row)
		assert.Equal(t, eventID, row.EventID)

		missing, err := repo.FindByEventID(ctx, uuid.New())
		require.NoError(t, err, "not found is nil, nil")
		assert.Nil(t, missing)

		require.NoError(t, repo.MarkWebhookDelivered(ctx, 11))
		require.NoError(t, repo.MarkBrokerPublished(ctx, 12))
		require.NoError(t, repo.MarkPublished(ctx, 13))

		n, err := repo.DeleteOlderThan(ctx, cutoff)
		require.NoError(t, err)
		assert.Equal(t, int64(3), n)

		n, err = repo.DeleteBySubjectUUID(ctx, subject)
		require.NoError(t, err)
		assert.Equal(t, int64(2), n)
	})
}

func TestOutboxRepository_FindByEventIDPropagatesError(t *testing.T) {
	db, mock := newEventMockDB(t)
	mock.ExpectQuery(`FROM "integration_event_outbox"`).WillReturnError(errors.New("boom"))

	row, err := NewOutboxRepository(db).FindByEventID(context.Background(), uuid.New())
	require.EqualError(t, err, "boom")
	assert.Nil(t, row)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestEventTypeRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewEventTypeRepository(db)
	rows := func(keys ...string) *sqlmock.Rows {
		r := sqlmock.NewRows([]string{"event_type_id", "key"})
		for i, k := range keys {
			r.AddRow(i+1, k)
		}
		return r
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE is_active = \$1 ORDER BY key ASC`).
		WithArgs(true).WillReturnRows(rows(EventTypeUserCreated, EventTypeUserUpdated))
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE is_active = \$1 AND tenant_id = \$2 ORDER BY key ASC`).
		WithArgs(true, int64(7)).WillReturnRows(rows(EventTypeUserCreated))
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE key = \$1 ORDER BY`).
		WithArgs(EventTypeUserCreated, 1).WillReturnRows(rows(EventTypeUserCreated))
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE key = \$1 ORDER BY`).
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE key = \$1 AND tenant_id = \$2 ORDER BY`).
		WithArgs(EventTypeUserCreated, int64(7), 1).WillReturnRows(rows(EventTypeUserCreated))
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE key = \$1 AND tenant_id = \$2 ORDER BY`).
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE key IN \(\$1,\$2\)`).
		WithArgs(EventTypeUserCreated, EventTypeUserUpdated).WillReturnRows(rows(EventTypeUserCreated, EventTypeUserUpdated))
	mock.ExpectQuery(`SELECT \* FROM "event_types" WHERE category = \$1 AND is_active = \$2 ORDER BY key ASC`).
		WithArgs("user", true).WillReturnRows(rows(EventTypeUserCreated))

	inTx(t, db, mock, func(ctx context.Context) {
		all, err := repo.FindAllActive(ctx)
		require.NoError(t, err)
		assert.Len(t, all, 2)

		byTenant, err := repo.FindActiveByTenantID(ctx, 7)
		require.NoError(t, err)
		assert.Len(t, byTenant, 1)

		et, err := repo.FindByKey(ctx, EventTypeUserCreated)
		require.NoError(t, err)
		require.NotNil(t, et)
		assert.Equal(t, EventTypeUserCreated, et.Key)

		et, err = repo.FindByKey(ctx, "missing")
		require.NoError(t, err, "not found is nil, nil")
		assert.Nil(t, et)

		et, err = repo.FindByKeyAndTenantID(ctx, EventTypeUserCreated, 7)
		require.NoError(t, err)
		require.NotNil(t, et)
		assert.Equal(t, EventTypeUserCreated, et.Key)

		et, err = repo.FindByKeyAndTenantID(ctx, "missing", 7)
		require.NoError(t, err, "not found is nil, nil")
		assert.Nil(t, et)

		byKeys, err := repo.FindByKeys(ctx, []string{EventTypeUserCreated, EventTypeUserUpdated})
		require.NoError(t, err)
		assert.Len(t, byKeys, 2)

		byCategory, err := repo.FindByCategory(ctx, "user")
		require.NoError(t, err)
		assert.Len(t, byCategory, 1)
	})
}

func TestEventTypeRepository_FindByKeyPropagatesError(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewEventTypeRepository(db)
	mock.ExpectQuery(`FROM "event_types"`).WillReturnError(errors.New("boom"))
	mock.ExpectQuery(`FROM "event_types"`).WillReturnError(errors.New("boom"))

	et, err := repo.FindByKey(context.Background(), "k")
	require.EqualError(t, err, "boom")
	assert.Nil(t, et)
	et, err = repo.FindByKeyAndTenantID(context.Background(), "k", 7)
	require.EqualError(t, err, "boom")
	assert.Nil(t, et)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTenantEventTypeRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewTenantEventTypeRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "tenant_event_types" WHERE tenant_id = \$1`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_event_type_id", "enabled"}).AddRow(1, true).AddRow(2, false))
	mock.ExpectQuery(`SELECT \* FROM "tenant_event_types" WHERE event_type_id = \$1 AND tenant_id = \$2 ORDER BY`).
		WithArgs(int64(3), int64(7), 1).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_event_type_id", "event_type_id"}).AddRow(1, 3))
	mock.ExpectQuery(`SELECT \* FROM "tenant_event_types" WHERE event_type_id = \$1 AND tenant_id = \$2 ORDER BY`).
		WillReturnError(gorm.ErrRecordNotFound)
	mock.ExpectQuery(`SELECT \* FROM "tenant_event_types" WHERE enabled = \$1 AND tenant_id = \$2`).
		WithArgs(false, int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_event_type_id", "enabled"}).AddRow(2, false))
	mock.ExpectQuery(`SELECT event_types.key FROM "tenant_event_types" JOIN event_types ON event_types.event_type_id = tenant_event_types.event_type_id WHERE tenant_event_types.enabled = \$1 AND tenant_event_types.tenant_id = \$2`).
		WithArgs(false, int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"key"}).AddRow(EventTypeUserCreated))

	inTx(t, db, mock, func(ctx context.Context) {
		all, err := repo.FindByTenantID(ctx, 7)
		require.NoError(t, err)
		assert.Len(t, all, 2)

		tet, err := repo.FindByTenantIDAndEventTypeID(ctx, 7, 3)
		require.NoError(t, err)
		require.NotNil(t, tet)
		assert.Equal(t, int64(3), tet.EventTypeID)

		tet, err = repo.FindByTenantIDAndEventTypeID(ctx, 7, 4)
		require.NoError(t, err, "not found is nil, nil")
		assert.Nil(t, tet)

		disabled, err := repo.FindDisabledByTenantID(ctx, 7)
		require.NoError(t, err)
		require.Len(t, disabled, 1)
		assert.False(t, disabled[0].Enabled)

		keys, err := repo.FindDisabledKeysByTenantID(ctx, 7)
		require.NoError(t, err)
		assert.Equal(t, []string{EventTypeUserCreated}, keys)
	})
}

func TestEventRouteRepository_JoinsRunInTxTransaction(t *testing.T) {
	db, mock := newEventMockDB(t)
	repo := NewEventRouteRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "event_routes" WHERE tenant_id = \$1 ORDER BY created_at ASC`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"event_route_id", "enabled"}).AddRow(1, true).AddRow(2, false))
	mock.ExpectQuery(`SELECT \* FROM "event_routes" WHERE enabled = \$1 AND tenant_id = \$2`).
		WithArgs(true, int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"event_route_id", "enabled"}).AddRow(1, true))
	mock.ExpectQuery(`SELECT \* FROM "event_routes" WHERE event_type_id = \$1 AND tenant_id = \$2 ORDER BY`).
		WithArgs(int64(3), int64(7), 1).
		WillReturnRows(sqlmock.NewRows([]string{"event_route_id", "event_type_id"}).AddRow(1, 3))
	mock.ExpectQuery(`SELECT \* FROM "event_routes" WHERE event_type_id = \$1 AND tenant_id = \$2 ORDER BY`).
		WillReturnError(gorm.ErrRecordNotFound)

	inTx(t, db, mock, func(ctx context.Context) {
		all, err := repo.FindByTenantID(ctx, 7)
		require.NoError(t, err)
		assert.Len(t, all, 2)

		enabled, err := repo.FindEnabledByTenantID(ctx, 7)
		require.NoError(t, err)
		require.Len(t, enabled, 1)
		assert.True(t, enabled[0].Enabled)

		route, err := repo.FindByTenantIDAndEventTypeID(ctx, 7, 3)
		require.NoError(t, err)
		require.NotNil(t, route)
		assert.Equal(t, int64(3), route.EventTypeID)

		route, err = repo.FindByTenantIDAndEventTypeID(ctx, 7, 4)
		require.NoError(t, err, "not found is nil, nil")
		assert.Nil(t, route)
	})
}

// PLT-042: the first switch-off of an event type creates the override row. GORM
// replaces a false with the column default when the model declares one, so the
// row was stored (and returned) as enabled. The zero value is dropped in the
// repository, so the regression is pinned here.
func TestTenantEventTypeRepository_CreateStoresFalse(t *testing.T) {
	db, mock := newEventMockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "tenant_event_types" \(.*"enabled".*\) VALUES`).
		WithArgs(sqlmock.AnyArg(), int64(1), int64(3), false, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_event_type_id"}).AddRow(9))
	mock.ExpectCommit()

	created, err := NewTenantEventTypeRepository(db).Create(context.Background(),
		&TenantEventType{TenantID: 1, EventTypeID: 3, Enabled: false})
	require.NoError(t, err)
	assert.False(t, created.Enabled)
	require.NoError(t, mock.ExpectationsWereMet())
}
