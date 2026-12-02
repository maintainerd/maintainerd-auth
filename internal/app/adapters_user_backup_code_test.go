package app

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Two recovery logins racing on one backup code: the loser's UPDATE matches no
// row and must fail, or one code yields two sessions (DAT-005).
func TestUserBackupCodeRepo_MarkUsed_SingleUse(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	repo := newUserMFABackupCodeRepo(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "user_mfa_backup_codes" SET .* WHERE backup_code_id = \$\d+ AND used = false`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if err := repo.MarkUsed(3); err != nil {
		t.Fatalf("first use: %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "user_mfa_backup_codes" SET`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	if err := repo.MarkUsed(3); err == nil {
		t.Fatal("second use of the same code succeeded")
	}
}
