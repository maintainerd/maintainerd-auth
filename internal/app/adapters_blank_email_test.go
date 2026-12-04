package app

import (
	"context"
	"testing"
)

// A blank email means "no email" and must never resolve to some other
// email-less user of the tenant (DAT-007). No query may run.
func TestEmailLookups_BlankEmailMatchesNobody(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()

	if u, err := newIDPUserRepo(db).FindByEmailAndTenantID(context.Background(), "", 1); u != nil || err != nil {
		t.Fatalf("idp: got %v, %v", u, err)
	}
	if u, err := newOAuthUserRepo(db).FindByEmailAndTenantID(context.Background(), "", 1); u != nil || err != nil {
		t.Fatalf("oauth: got %v, %v", u, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
