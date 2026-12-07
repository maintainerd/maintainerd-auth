package app

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// The recovery-login client lookup loads the tenant, so the token realm is the
// tenant name like every other login and token exchange accepts it (ARC-022).
func TestUserClientRepo_FindByClientIDAndIdentityProvider_LoadsTenant(t *testing.T) {
	db, mock, done := newIdentityAdapterDB(t)
	defer done()
	repo := newUserClientRepo(db)

	mock.ExpectQuery(`SELECT .* FROM "clients"`).
		WillReturnRows(sqlmock.NewRows([]string{"client_id", "tenant_id", "identifier"}).AddRow(7, 3, "client-id"))
	mock.ExpectQuery(`SELECT .* FROM "tenants" WHERE "tenants"."tenant_id" = \$1`).
		WithArgs(3).
		WillReturnRows(sqlmock.NewRows([]string{"tenant_id", "name"}).AddRow(3, "acme"))

	c, err := repo.FindByClientIDAndIdentityProvider(context.Background(), "client-id", "")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if c.Tenant == nil || c.Tenant.Name != "acme" {
		t.Fatalf("tenant not loaded: %+v", c.Tenant)
	}
}
