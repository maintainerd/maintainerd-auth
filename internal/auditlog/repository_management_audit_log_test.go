package auditlog

import (
	"context"
	"regexp"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func newAuditLogMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{})
	require.NoError(t, err)

	t.Cleanup(func() {
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	return db, mock
}

func auditLogRows(entryUUID uuid.UUID, actorName string, clientName string) *sqlmock.Rows {
	now := time.Date(2026, 7, 24, 10, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"management_audit_log_id",
		"management_audit_log_uuid",
		"tenant_id",
		"actor_user_id",
		"actor_client_id",
		"action",
		"resource_type",
		"resource_id",
		"changes",
		"outcome",
		"created_at",
		"actor_user_name",
		"actor_client_name",
	}).AddRow(
		int64(1),
		entryUUID,
		int64(42),
		int64(7),
		nil,
		"user.updated",
		"user",
		"user-123",
		[]byte(`{}`),
		"success",
		now,
		actorName,
		clientName,
	)
}

func TestManagementAuditLogRepository_FindByUUIDAndTenantIDIncludesActorLabels(t *testing.T) {
	db, mock := newAuditLogMockGormDB(t)
	entryUUID := uuid.New()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT`)+`(?s).*actor_user_name.*actor_client_name.*FROM "management_audit_log".*LEFT JOIN users.*users\.tenant_id = COALESCE\(management_audit_log\.actor_tenant_id, management_audit_log\.tenant_id\).*LEFT JOIN profiles.*LEFT JOIN clients.*WHERE.*management_audit_log_uuid.*tenant_id.*ORDER BY.*LIMIT`).
		WithArgs(entryUUID, int64(42), 1).
		WillReturnRows(auditLogRows(entryUUID, "Jane Admin", ""))

	got, err := NewManagementAuditLogRepository(db).FindByUUIDAndTenantID(context.Background(), entryUUID, 42)

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, entryUUID, got.ManagementAuditLogUUID)
	require.NotNil(t, got.ActorUserName)
	assert.Equal(t, "Jane Admin", *got.ActorUserName)
}

// DAT-027: the list counts at most CountCap+1 rows instead of the whole log.
func TestManagementAuditLogRepository_FindPaginated_CapsTheCount(t *testing.T) {
	run := func(t *testing.T, counted int64) (total int64, estimate bool) {
		t.Helper()
		db, mock := newAuditLogMockGormDB(t)
		mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "management_audit_log" WHERE .*LIMIT \$\d+\) AS capped`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(counted))
		mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"management_audit_log_id"}))
		_, total, estimate, err := NewManagementAuditLogRepository(db).FindPaginated(context.Background(), 7, ManagementAuditLogFilter{Page: 1, Limit: 20})
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
		return total, estimate
	}

	t.Run("a small log is counted exactly", func(t *testing.T) {
		total, estimate := run(t, 41)
		assert.Equal(t, int64(41), total)
		assert.False(t, estimate)
	})
	t.Run("the cap itself is still exact", func(t *testing.T) {
		total, estimate := run(t, database.CountCap)
		assert.Equal(t, int64(database.CountCap), total)
		assert.False(t, estimate)
	})
	t.Run("one past the cap is the cap, flagged as an estimate", func(t *testing.T) {
		total, estimate := run(t, database.CountCap+1)
		assert.Equal(t, int64(database.CountCap), total)
		assert.True(t, estimate)
	})
}

// UIX-275: one `search` term is an OR group over action and resource type, bound
// as an escaped parameter, so it ANDs with the tenant scope and the filters.
func TestManagementAuditLogRepository_FindPaginated_Search(t *testing.T) {
	db, mock := newAuditLogMockGormDB(t)
	term := "100%_role"
	like := "%100\\%\\_role%"
	mock.ExpectQuery(`SELECT count\(\*\) FROM \(SELECT 1 FROM "management_audit_log" WHERE \(\(LOWER\(management_audit_log.action\) LIKE \$1 ESCAPE '\\' OR LOWER\(management_audit_log.resource_type\) LIKE \$2 ESCAPE '\\'\)\) AND management_audit_log.tenant_id = \$3`).
		WithArgs(like, like, int64(7), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT`).WillReturnRows(sqlmock.NewRows([]string{"management_audit_log_id"}))

	_, _, _, err := NewManagementAuditLogRepository(db).FindPaginated(context.Background(), 7, ManagementAuditLogFilter{Search: &term, Page: 1, Limit: 20})
	require.NoError(t, err)
}

// UIX-274: the distinct resource types of one tenant's log, sorted.
func TestManagementAuditLogRepository_ListResourceTypes(t *testing.T) {
	t.Run("returns the tenant's types", func(t *testing.T) {
		db, mock := newAuditLogMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT .*resource_type.* FROM "management_audit_log" WHERE .*management_audit_log.tenant_id = \$1 .*ORDER BY management_audit_log.resource_type ASC`).
			WithArgs(int64(7)).
			WillReturnRows(sqlmock.NewRows([]string{"resource_type"}).AddRow("profile").AddRow("route"))
		got, err := NewManagementAuditLogRepository(db).ListResourceTypes(context.Background(), 7)
		require.NoError(t, err)
		assert.Equal(t, []string{"profile", "route"}, got)
	})
	t.Run("surfaces a database error", func(t *testing.T) {
		db, mock := newAuditLogMockGormDB(t)
		mock.ExpectQuery(`SELECT DISTINCT`).WillReturnError(assert.AnError)
		_, err := NewManagementAuditLogRepository(db).ListResourceTypes(context.Background(), 7)
		require.Error(t, err)
	})
}
