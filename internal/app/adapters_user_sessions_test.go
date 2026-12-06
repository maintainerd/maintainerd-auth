package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/maintainerd/maintainerd-auth/internal/authn"
)

// user's WithTx hands the revoker a transaction; the revoke must run on it.
func TestSessionRevokerAdapter_WithTxRevokesOnTheTransaction(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "user_sessions" SET`).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectRollback()

	tx := db.Begin()
	revoker := sessionRevokerAdapter{sessions: authn.NewUserSessionRepository(db)}.WithTx(tx)
	if err := revoker.RevokeAllByUserID(context.Background(), 7, "user_deleted"); err != nil {
		t.Fatalf("RevokeAllByUserID: %v", err)
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
