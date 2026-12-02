package app

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Invites are soft-deleted; a deleted pending invite must not keep a
// registration flow looking in use (DAT-004).
func TestIdpRegistrationFlowInviteCounter_IgnoresSoftDeletedInvites(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	mock.ExpectQuery(`SELECT count\(\*\) FROM "invites" WHERE registration_flow_id = \$1 AND status = \$2 AND deleted_at IS NULL`).
		WithArgs(int64(9), "pending").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	n, err := newIDPRegistrationFlowInviteCounter(db).CountPendingByRegistrationFlowID(9)
	if err != nil || n != 0 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
