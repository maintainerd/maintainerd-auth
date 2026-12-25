package invite

import (
	"context"
	"os"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	_ = signedurl.Configure([]byte("test-secret-key-for-hmac"))
	os.Exit(m.Run())
}

func newMockGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	gormDB, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	return gormDB, mock
}

// captureAuditLogger keeps every audit row the service writes.
type captureAuditLogger struct{ entries []auditlog.LogEntry }

func (c *captureAuditLogger) Log(_ context.Context, e auditlog.LogEntry) error {
	c.entries = append(c.entries, e)
	return nil
}

// testAudit is the service's required recorder, capturing into the logger.
func testAudit(t *testing.T) (*auditlog.Recorder, *captureAuditLogger) {
	t.Helper()
	l := &captureAuditLogger{}
	rec, err := auditlog.NewRecorder(l, nil)
	require.NoError(t, err)
	return rec, l
}

// newTestInviteService builds the service through its constructor.
func newTestInviteService(t *testing.T, d InviteServiceDeps) *inviteService {
	if d.Users == nil {
		d.Users = fakeUsers{}
	}
	t.Helper()
	if d.Audit == nil {
		d.Audit, _ = testAudit(t)
	}
	svc, err := NewInviteService(d)
	require.NoError(t, err)
	return svc.(*inviteService)
}

func noopAudit(t *testing.T) *auditlog.Recorder {
	rec, _ := testAudit(t)
	return rec
}

// txDB is a database that takes one transaction, whichever way it ends.
func txDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, mock := newMockGormDB(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectBegin()
	mock.ExpectCommit()
	mock.ExpectRollback()
	return db
}
