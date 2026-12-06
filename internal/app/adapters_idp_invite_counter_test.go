package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/maintainerd/maintainerd-auth/internal/platform/database"
)

// Invites are soft-deleted; a deleted pending invite must not keep a
// registration flow looking in use (DAT-004).
func TestIdpRegistrationFlowInviteCounter_IgnoresSoftDeletedInvites(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	mock.ExpectQuery(`SELECT count\(\*\) FROM "invites" WHERE registration_flow_id = \$1 AND status = \$2 AND deleted_at IS NULL`).
		WithArgs(int64(9), "pending").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	n, err := newIDPRegistrationFlowInviteCounter(db).CountPendingByRegistrationFlowID(context.Background(), 9)
	if err != nil || n != 0 {
		t.Fatalf("count = %d, err = %v", n, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// The count and the permission read join the transaction ctx carries, so a
// flow deletion and a role attach see their own uncommitted writes (ADR-0005).
func TestIdpNarrowReaders_JoinTheTransactionInCtx(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT count\(\*\) FROM "invites"`).
		WithArgs(int64(9), "pending").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(`SELECT "permissions"."name" FROM "role_permissions" JOIN permissions`).
		WithArgs(int64(4)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("user:read"))
	mock.ExpectCommit()

	err := database.RunInTx(context.Background(), db, func(ctx context.Context) error {
		n, err := newIDPRegistrationFlowInviteCounter(db).CountPendingByRegistrationFlowID(ctx, 9)
		if err != nil || n != 2 {
			t.Fatalf("count = %d, err = %v", n, err)
		}
		names, err := newIDPRolePermissionNameReader(db).FindPermissionNamesByRoleID(ctx, 4)
		if err != nil || len(names) != 1 || names[0] != "user:read" {
			t.Fatalf("names = %v, err = %v", names, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
