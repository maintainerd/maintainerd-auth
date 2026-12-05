package webhook

import (
	"context"
	"database/sql/driver"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func endpointEventRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"webhook_endpoint_event_id", "webhook_endpoint_event_uuid", "webhook_endpoint_id", "event_type_id"})
}

func TestWebhookEndpointEventRepository_WithTx(t *testing.T) {
	db, mock := newWebhookEndpointMockGormDB(t)
	mock.ExpectBegin()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	mock.ExpectQuery(`SELECT \* FROM "webhook_endpoint_events" WHERE webhook_endpoint_id = \$1`).
		WithArgs(int64(4)).
		WillReturnRows(endpointEventRows())
	mock.ExpectRollback()

	_, err := NewWebhookEndpointEventRepository(db).WithTx(tx).FindByEndpointID(context.Background(), 4)

	require.NoError(t, err)
	require.NoError(t, tx.Rollback().Error)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestWebhookEndpointEventRepository_FindByEndpointID(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "webhook_endpoint_events" WHERE webhook_endpoint_id = \$1$`).
			WithArgs(int64(4)).
			WillReturnRows(endpointEventRows().AddRow(1, uuid.New(), 4, 5).AddRow(2, uuid.New(), 4, 6))

		subs, err := NewWebhookEndpointEventRepository(db).FindByEndpointID(context.Background(), 4)

		require.NoError(t, err)
		require.Len(t, subs, 2)
		assert.Equal(t, int64(5), subs[0].EventTypeID)
		assert.Equal(t, int64(6), subs[1].EventTypeID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("query error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "webhook_endpoint_events"`).WillReturnError(assert.AnError)

		_, err := NewWebhookEndpointEventRepository(db).FindByEndpointID(context.Background(), 4)

		require.ErrorIs(t, err, assert.AnError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestWebhookEndpointEventRepository_ExistsByEndpointAndEventKey(t *testing.T) {
	const query = `SELECT count\(\*\) FROM webhook_endpoint_events AS wee JOIN event_types et ON et.event_type_id = wee.event_type_id WHERE wee.webhook_endpoint_id = \$1 AND et.key = \$2`
	for name, tc := range map[string]struct {
		count int
		want  bool
	}{
		"subscribed":     {count: 1, want: true},
		"not subscribed": {count: 0, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			db, mock := newWebhookEndpointMockGormDB(t)
			mock.ExpectQuery(query).
				WithArgs(int64(4), "user.created").
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.count))

			ok, err := NewWebhookEndpointEventRepository(db).ExistsByEndpointAndEventKey(context.Background(), 4, "user.created")

			require.NoError(t, err)
			assert.Equal(t, tc.want, ok)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}

	t.Run("query error", func(t *testing.T) {
		db, mock := newWebhookEndpointMockGormDB(t)
		mock.ExpectQuery(query).WillReturnError(assert.AnError)

		ok, err := NewWebhookEndpointEventRepository(db).ExistsByEndpointAndEventKey(context.Background(), 4, "user.created")

		require.ErrorIs(t, err, assert.AnError)
		assert.False(t, ok)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestWebhookEndpointEventRepository_Deletes(t *testing.T) {
	cases := map[string]struct {
		query string
		args  []driver.Value
		call  func(WebhookEndpointEventRepository) error
	}{
		"DeleteByEndpointIDAndEventTypeID": {
			query: `DELETE FROM "webhook_endpoint_events" WHERE webhook_endpoint_id = \$1 AND event_type_id = \$2`,
			args:  []driver.Value{int64(4), int64(5)},
			call: func(r WebhookEndpointEventRepository) error {
				return r.DeleteByEndpointIDAndEventTypeID(context.Background(), 4, 5)
			},
		},
	}
	for name, tc := range cases {
		t.Run(name+" success", func(t *testing.T) {
			db, mock := newWebhookEndpointMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(tc.query).WithArgs(tc.args...).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()

			require.NoError(t, tc.call(NewWebhookEndpointEventRepository(db)))
			assert.NoError(t, mock.ExpectationsWereMet())
		})
		t.Run(name+" exec error", func(t *testing.T) {
			db, mock := newWebhookEndpointMockGormDB(t)
			mock.ExpectBegin()
			mock.ExpectExec(tc.query).WillReturnError(assert.AnError)
			mock.ExpectRollback()

			require.ErrorIs(t, tc.call(NewWebhookEndpointEventRepository(db)), assert.AnError)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
