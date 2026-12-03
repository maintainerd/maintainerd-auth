package user

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// IDP-019: an erased account must stop working at once and stop listing as
// active. AnonymizeUser used to leave users.status = 'active' and the cached
// user context (keyed by identity sub) alive until its TTL.
func TestUserService_AnonymizeUser_DeactivatesAndDropsCachedContext(t *testing.T) {
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "user_identities" WHERE user_id = \$1`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"user_identity_id", "user_id", "sub"}).AddRow(1, 42, "sub-builtin").AddRow(2, 42, "sub-google"))
	mock.ExpectQuery(`SELECT "user_id","user_uuid","username","email","phone" FROM "users" WHERE user_id = \$1`).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "user_uuid", "username", "email"}).AddRow(42, uuid.New(), "bob", "bob@example.com"))
	// Anchored at the WHERE: no "deleted_at IS NULL", so an admin soft-deleted
	// account and its profiles are erased too, with the extra PII columns.
	mock.ExpectExec(`UPDATE "users" SET .*"external_id"=.*"last_login_at"=.*"metadata"=.*"status"=.* WHERE user_id = \$\d+$`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE "profiles" SET "birthdate"=.*"gender"=.*"metadata"=.* WHERE user_id = \$\d+$`).WillReturnResult(sqlmock.NewResult(0, 1))
	// The rest of the cascade (pictures, account links, lockouts, factor
	// tables, sessions, refresh tokens, consents, the audit-trail
	// pseudonymisation) is not what this test is about.
	for range 24 {
		mock.ExpectExec(`.`).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectCommit()

	inv := &recordingInvalidator{}
	svc := &userService{db: db, cacheInvalidator: inv}
	require.NoError(t, svc.AnonymizeUser(context.Background(), 42))

	assert.ElementsMatch(t, []string{"sub-builtin", "sub-google"}, inv.subs)
	assert.NoError(t, mock.ExpectationsWereMet())
}
