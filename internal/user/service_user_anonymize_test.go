package user

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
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
	mock.ExpectExec(`UPDATE "users" SET .*"status"=`).WillReturnResult(sqlmock.NewResult(0, 1))
	// The rest of the cascade (profiles, pictures, factor tables, sessions,
	// refresh tokens, consents) is not what this test is about.
	for range 17 {
		mock.ExpectExec(`.`).WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectCommit()

	inv := &recordingInvalidator{}
	svc := &userService{db: db, cacheInvalidator: inv}
	require.NoError(t, svc.AnonymizeUser(context.Background(), 42))

	assert.ElementsMatch(t, []string{"sub-builtin", "sub-google"}, inv.subs)
	assert.NoError(t, mock.ExpectationsWereMet())
}
