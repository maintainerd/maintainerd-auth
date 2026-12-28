package authevent

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/maintainerd/maintainerd-auth/internal/platform/pagination"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newAuthEventMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return db, mock
}

func authEventRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"auth_event_id",
		"auth_event_uuid",
		"tenant_id",
		"ip_address",
		"category",
		"event_type",
		"severity",
		"result",
		"metadata",
		"created_at",
	})
}

func TestAuthEventRepository_FindPaginated(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	tenantID := int64(1)
	actorID := int64(2)
	targetID := int64(3)
	category := AuthEventCategoryAuthn
	eventType := AuthEventTypeLoginSuccess
	severity := AuthEventSeverityInfo
	resultValue := AuthEventResultSuccess
	from := time.Now().Add(-time.Hour).UTC()
	to := time.Now().UTC()
	eventUUID := uuid.New()

	// Tenant-scoped capped count runs FIRST, without ORDER BY (DAT-025).
	mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "auth_events" WHERE actor_user_id = \$1 AND target_user_id = \$2 AND category = \$3 AND event_type ILIKE \$4 AND severity = \$5 AND result = \$6 AND created_at >= \$7 AND created_at <= \$8 AND tenant_id = \$9 LIMIT \$10\) AS capped`).
		WithArgs(actorID, targetID, category, database.EscapeLike(eventType)+"%", severity, resultValue, from, to, tenantID, database.CountCap+1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE actor_user_id = \$1 AND target_user_id = \$2 AND category = \$3 AND event_type ILIKE \$4 AND severity = \$5 AND result = \$6 AND created_at >= \$7 AND created_at <= \$8 AND tenant_id = \$9 ORDER BY created_at DESC, auth_event_id DESC LIMIT \$10`).
		WithArgs(actorID, targetID, category, database.EscapeLike(eventType)+"%", severity, resultValue, from, to, tenantID, 10).
		WillReturnRows(authEventRows().AddRow(1, eventUUID, tenantID, "10.0.0.1", category, eventType, severity, resultValue, []byte(`{}`), to))

	repo := NewAuthEventRepository(db)
	page, err := repo.FindPaginated(context.Background(), AuthEventRepositoryGetFilter{
		TenantID:     &tenantID,
		ActorUserID:  &actorID,
		TargetUserID: &targetID,
		Category:     &category,
		EventType:    &eventType,
		Severity:     &severity,
		Result:       &resultValue,
		DateFrom:     &from,
		DateTo:       &to,
		SortBy:       "event_type",
		SortOrder:    "asc",
		Page:         1,
		Limit:        10,
	})

	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	assert.Equal(t, eventUUID, page.Data[0].AuthEventUUID)
	assert.Equal(t, int64(1), page.Total, "total must reflect the tenant-scoped count")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestAuthEventRepository_FindPaginated_HonoursPage: the console and gRPC page
// by number and send no cursor. Page 2 used to come back as page 1 with no
// page count (keyset ignored Page); it is OFFSET (page-1)*limit, newest first,
// ordered so idx_auth_events_tenant_created serves it (DAT-011).
func TestAuthEventRepository_FindPaginated_HonoursPage(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	tenantID := int64(1)
	mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "auth_events" WHERE tenant_id = \$1 LIMIT \$2\) AS capped`).
		WithArgs(tenantID, database.CountCap+1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(25))
	mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE tenant_id = \$1 ORDER BY created_at DESC, auth_event_id DESC LIMIT \$2 OFFSET \$3`).
		WithArgs(tenantID, 10, 10).
		WillReturnRows(authEventRows())

	page, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID, Page: 2, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Page)
	assert.Equal(t, 3, page.TotalPages)
	assert.Equal(t, int64(25), page.Total)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// A caller that sends a cursor still gets keyset pages on auth_event_id.
func TestAuthEventRepository_FindPaginated_Cursor(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	tenantID, cursor := int64(1), int64(500)
	mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "auth_events" WHERE tenant_id = \$1 LIMIT \$2\) AS capped`).
		WithArgs(tenantID, database.CountCap+1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE auth_event_id < \$1 AND tenant_id = \$2 ORDER BY auth_event_id DESC LIMIT \$3`).
		WithArgs(cursor, tenantID, 11).
		WillReturnRows(authEventRows())

	_, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID, Limit: 10, Cursor: &cursor})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestAuthEventRepository_FindPaginated_CapsTheTotal is DAT-025: a tenant with
// more events than database.CountCap gets a capped total marked as an
// estimate, in page and cursor mode, and include_total=false skips the count.
func TestAuthEventRepository_FindPaginated_CapsTheTotal(t *testing.T) {
	tenantID := int64(1)
	capped := `SELECT count\(\*\) FROM \(SELECT 1 FROM "auth_events" WHERE tenant_id = \$1 LIMIT \$2\) AS capped`

	t.Run("page", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(capped).WithArgs(tenantID, database.CountCap+1).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(database.CountCap + 1))
		mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE tenant_id = \$1 ORDER BY created_at DESC, auth_event_id DESC LIMIT \$2`).
			WithArgs(tenantID, pagination.DefaultPageSize).WillReturnRows(authEventRows())

		page, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID})
		require.NoError(t, err)
		assert.Equal(t, int64(database.CountCap), page.Total)
		assert.True(t, page.TotalIsEstimate)
		assert.Equal(t, 1, page.Page)
		assert.Equal(t, pagination.DefaultPageSize, page.Limit)
		assert.Equal(t, (database.CountCap+pagination.DefaultPageSize-1)/pagination.DefaultPageSize, page.TotalPages)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("cursor", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		cursor := int64(500)
		mock.ExpectQuery(capped).WithArgs(tenantID, database.CountCap+1).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(database.CountCap + 1))
		mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE auth_event_id < \$1 AND tenant_id = \$2 ORDER BY auth_event_id DESC LIMIT \$3`).
			WithArgs(cursor, tenantID, 11).WillReturnRows(authEventRows())

		page, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID, Limit: 10, Cursor: &cursor})
		require.NoError(t, err)
		assert.Equal(t, int64(database.CountCap), page.Total)
		assert.True(t, page.TotalIsEstimate)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("include_total=false", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE tenant_id = \$1 ORDER BY created_at DESC, auth_event_id DESC LIMIT \$2`).
			WithArgs(tenantID, 10).WillReturnRows(authEventRows())

		ctx := pagination.WithoutTotal(context.Background())
		page, err := NewAuthEventRepository(db).FindPaginated(ctx, AuthEventRepositoryGetFilter{TenantID: &tenantID, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, int64(pagination.TotalOmitted), page.Total)
		assert.Equal(t, pagination.TotalOmitted, page.TotalPages)
		assert.False(t, page.TotalIsEstimate)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("count error", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(capped).WithArgs(tenantID, database.CountCap+1).WillReturnError(errors.New("db down"))

		_, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID})
		require.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestAuthEventRepository_FindByUUIDAndTenantID(t *testing.T) {
	eventUUID := uuid.New()
	now := time.Now().UTC()

	t.Run("success", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE auth_event_uuid = \$1 AND tenant_id = \$2 ORDER BY "auth_events"."auth_event_id" LIMIT \$3`).
			WithArgs(eventUUID.String(), int64(1), 1).
			WillReturnRows(authEventRows().AddRow(1, eventUUID, 1, "10.0.0.1", AuthEventCategoryAuthn, AuthEventTypeLoginSuccess, AuthEventSeverityInfo, AuthEventResultSuccess, []byte(`{}`), now))

		result, err := NewAuthEventRepository(db).FindByUUIDAndTenantID(context.Background(), eventUUID.String(), 1)

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.Equal(t, eventUUID, result.AuthEventUUID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found returns nil", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE auth_event_uuid = \$1 AND tenant_id = \$2 ORDER BY "auth_events"."auth_event_id" LIMIT \$3`).
			WithArgs(eventUUID.String(), int64(1), 1).
			WillReturnRows(authEventRows())

		result, err := NewAuthEventRepository(db).FindByUUIDAndTenantID(context.Background(), eventUUID.String(), 1)

		require.NoError(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE auth_event_uuid = \$1 AND tenant_id = \$2`).
			WithArgs(eventUUID.String(), int64(1), 1).
			WillReturnError(assert.AnError)

		result, err := NewAuthEventRepository(db).FindByUUIDAndTenantID(context.Background(), eventUUID.String(), 1)

		require.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestAuthEventRepository_FindByDateRange(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	from := time.Now().Add(-time.Hour).UTC()
	to := time.Now().UTC()
	eventUUID := uuid.New()

	mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE \(created_at BETWEEN \$1 AND \$2\) AND tenant_id = \$3 ORDER BY created_at DESC`).
		WithArgs(from, to, int64(1)).
		WillReturnRows(authEventRows().AddRow(1, eventUUID, 1, "10.0.0.1", AuthEventCategoryAuthn, AuthEventTypeLoginSuccess, AuthEventSeverityInfo, AuthEventResultSuccess, []byte(`{}`), to))

	events, err := NewAuthEventRepository(db).FindByDateRange(context.Background(), 1, from, to)

	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, eventUUID, events[0].AuthEventUUID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAuthEventRepository_DeleteOlderThan(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	cutoff := time.Now().Add(-365 * 24 * time.Hour).UTC()

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT set_config\('maintainerd\.allow_auth_event_delete', \$1, true\)`).
		WithArgs("retention").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "auth_events" WHERE created_at < \$1`).
		WithArgs(cutoff).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()

	count, err := NewAuthEventRepository(db).DeleteOlderThan(context.Background(), cutoff)

	require.NoError(t, err)
	assert.Equal(t, int64(3), count)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAuthEventRepository_DeleteExpiredByAuditConfig(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT set_config\('maintainerd\.allow_auth_event_delete', \$1, true\)`).
		WithArgs("retention").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)DELETE FROM auth_events\s+WHERE \(auth_event_id, created_at\) IN \(\s*SELECT .* LIMIT \$4\)`).
		WithArgs(now, now, 90, 10000).
		WillReturnResult(sqlmock.NewResult(0, 4))
	mock.ExpectCommit()

	count, err := NewAuthEventRepository(db).DeleteExpiredByAuditConfig(context.Background(), now, 90)

	require.NoError(t, err)
	assert.Equal(t, int64(4), count)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAuthEventRepository_ImmutableGenericMutations(t *testing.T) {
	db, _ := newAuthEventMockGormDB(t)
	repo := NewAuthEventRepository(db)

	_, err := repo.CreateOrUpdate(context.Background(), &AuthEvent{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "append-only")

	_, err = repo.UpdateByUUID(context.Background(), uuid.New(), map[string]any{"result": AuthEventResultFailure})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "immutable")

	_, err = repo.UpdateByID(context.Background(), 1, map[string]any{"result": AuthEventResultFailure})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "immutable")

	err = repo.DeleteByUUID(context.Background(), uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "retention or tenant deletion")

	err = repo.DeleteByID(context.Background(), 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "retention or tenant deletion")
}

func TestAuthEventRepository_CountByEventType(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "auth_events" WHERE event_type = \$1 AND tenant_id = \$2`).
			WithArgs(AuthEventTypeLoginSuccess, int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

		count, err := NewAuthEventRepository(db).CountByEventType(context.Background(), AuthEventTypeLoginSuccess, 1)

		require.NoError(t, err)
		assert.Equal(t, int64(5), count)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("repo error", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM "auth_events" WHERE event_type = \$1 AND tenant_id = \$2`).
			WithArgs(AuthEventTypeLoginSuccess, int64(1)).
			WillReturnError(assert.AnError)

		count, err := NewAuthEventRepository(db).CountByEventType(context.Background(), AuthEventTypeLoginSuccess, 1)

		require.Error(t, err)
		assert.Equal(t, int64(0), count)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// DAT-028: the mock refuses a BEGIN it was not told to expect.
func TestAuthEventRepository_CreateIsOneStatement(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	mock.ExpectQuery(`INSERT INTO "auth_events"`).
		WillReturnRows(sqlmock.NewRows([]string{"auth_event_id"}).AddRow(7))

	_, err := NewAuthEventRepository(db).Create(context.Background(), &AuthEvent{TenantID: 1, Category: "AUTHN"})

	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAuthEventRepository_JoinsTheTransactionInCtx(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT count\(\*\) FROM "auth_events"`).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectCommit()

	repo := NewAuthEventRepository(db)
	var n int64
	require.NoError(t, database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		var err error
		n, err = repo.CountByEventType(ctx, "login", 1)
		return err
	}))
	assert.Equal(t, int64(2), n)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestAuthEventRepository_CountByEventTypeSince(t *testing.T) {
	since := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	const q = `SELECT count\(\*\) FROM "auth_events" WHERE \(event_type = \$1 AND created_at >= \$2\) AND tenant_id = \$3$`
	t.Run("success", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(q).WithArgs(AuthEventTypeLoginFail, since, int64(1)).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
		n, err := NewAuthEventRepository(db).CountByEventTypeSince(context.Background(), AuthEventTypeLoginFail, 1, since)
		require.NoError(t, err)
		assert.Equal(t, int64(5), n)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	t.Run("repo error", func(t *testing.T) {
		db, mock := newAuthEventMockGormDB(t)
		mock.ExpectQuery(q).WillReturnError(assert.AnError)
		_, err := NewAuthEventRepository(db).CountByEventTypeSince(context.Background(), AuthEventTypeLoginFail, 1, since)
		require.Error(t, err)
	})
}

// UIX-275: one `search` term is an OR group over event type (prefix) and address
// (prefix), with the LIKE wildcards escaped, ANDed with the tenant scope.
func TestAuthEventRepository_FindPaginated_Search(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	tenantID := int64(1)
	term := "10.0_"
	like := "10.0\\_%"
	mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "auth_events" WHERE \(\(event_type ILIKE \$1 ESCAPE '\\' OR host\(ip_address\) ILIKE \$2 ESCAPE '\\'\)\) AND tenant_id = \$3 LIMIT \$4\) AS capped`).
		WithArgs(like, like, tenantID, sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT \* FROM "auth_events" WHERE \(\(event_type ILIKE \$1 ESCAPE '\\' OR host\(ip_address\) ILIKE \$2 ESCAPE '\\'\)\) AND tenant_id = \$3 ORDER BY created_at DESC, auth_event_id DESC LIMIT \$4`).
		WithArgs(like, like, tenantID, 10).
		WillReturnRows(authEventRows())

	_, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID, Search: &term, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// A term that names users finds their events as well.
func TestAuthEventRepository_FindPaginated_SearchUsers(t *testing.T) {
	db, mock := newAuthEventMockGormDB(t)
	tenantID, term := int64(1), "maya"
	where := `event_type ILIKE \$1 ESCAPE '\\' OR host\(ip_address\) ILIKE \$2 ESCAPE '\\' OR actor_user_id IN \(\$3\) OR target_user_id IN \(\$4\)`
	mock.ExpectQuery(`SELECT count.*` + where).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT \* FROM "auth_events".*` + where).WillReturnRows(authEventRows())

	_, err := NewAuthEventRepository(db).FindPaginated(context.Background(), AuthEventRepositoryGetFilter{TenantID: &tenantID, Search: &term, SearchUserIDs: []int64{7}, Page: 1, Limit: 10})
	require.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
